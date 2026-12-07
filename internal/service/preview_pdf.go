package service

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"publikasi-ai/internal/models"
)

//go:embed idml_to_pdf.py
var idmlToPDFScript string

const (
	previewRenderWorkers = 4
	previewRenderTimeout = 5 * time.Minute
	previewMaxEntryBytes = 128 << 20
	previewRenderVersion = 5
)

var linkURIRe = regexp.MustCompile(`LinkResourceURI="([^"]+)"`)
var pdfPagesRe = regexp.MustCompile(`(?m)^Pages:\s+([0-9]+)`)
var pageItemBlockRe = regexp.MustCompile(`(?s)<(Image|PDF|EPS|SVG)\b([^>]*)>(.*?)</(Image|PDF|EPS|SVG)>`)
var selfAttrRe = regexp.MustCompile(`\bSelf="([^"]+)"`)

// PreviewPDFResult is a rendered publication PDF built from the project's
// actual templates.
type PreviewPDFResult struct {
	RelPath  string
	URL      string
	Pages    int
	Warnings []string
}

// PreviewRenderer turns uploaded templates into a single PDF that mirrors the
// original InDesign/Word layout as closely as the available tooling allows.
type PreviewRenderer struct {
	Storage   *Storage
	BaseURL   string
	LinksDirs []string

	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

func NewPreviewRenderer(storage *Storage, baseURL string, linksDirs []string) *PreviewRenderer {
	dirs := make([]string, 0, len(linksDirs)+2)
	seen := make(map[string]bool)
	add := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		abs, err := filepath.Abs(dir)
		if err == nil {
			dir = abs
		}
		if !seen[dir] {
			seen[dir] = true
			dirs = append(dirs, dir)
		}
	}
	for _, dir := range linksDirs {
		add(dir)
	}
	if storage != nil {
		add(filepath.Join(storage.Root, "..", "links"))
	}
	if exe, err := os.Executable(); err == nil {
		base := filepath.Dir(exe)
		add(filepath.Join(base, "..", "links"))
		add(filepath.Join(base, "..", "..", "links"))
	}

	return &PreviewRenderer{
		Storage:   storage,
		BaseURL:   baseURL,
		LinksDirs: dirs,
		locks:     make(map[string]*sync.Mutex),
	}
}

func (r *PreviewRenderer) projectLock(projectID string) *sync.Mutex {
	r.mu.Lock()
	defer r.mu.Unlock()
	if mutex, ok := r.locks[projectID]; ok {
		return mutex
	}
	mutex := &sync.Mutex{}
	r.locks[projectID] = mutex
	return mutex
}

// Render builds (or reuses) the preview PDF for a project. When force is true
// the cached PDF is ignored and the templates are rendered again.
func (r *PreviewRenderer) Render(ctx context.Context, projectID string, templates []models.Template, tables []models.Table, overrides []models.ContentOverride, images []models.ImageOverride, extras []models.ExtraPage, deletions []models.PageDeletion, duplicates []models.PageDuplicate, force bool) (PreviewPDFResult, error) {
	lock := r.projectLock(projectID)
	lock.Lock()
	defer lock.Unlock()

	cacheDir := filepath.Join(r.Storage.Root, "previews")
	pdfPath := filepath.Join(cacheDir, projectID+".pdf")
	sigPath := pdfPath + ".sig"
	pagesPath := pdfPath + ".pages"
	warnPath := pdfPath + ".json"

	signature := previewSignature(templates, r.LinksDirs, tables, overrides, images, extras, deletions, duplicates)
	if !force {
		if cachedSignature, err := os.ReadFile(sigPath); err == nil && strings.TrimSpace(string(cachedSignature)) == signature {
			if _, err := os.Stat(pdfPath); err == nil {
				pages, _ := strconv.Atoi(strings.TrimSpace(readFileString(pagesPath)))
				warnings := readWarnings(warnPath)
				rel := filepath.ToSlash(filepath.Join("previews", projectID+".pdf"))
				return PreviewPDFResult{RelPath: rel, URL: r.Storage.URL(r.BaseURL, rel), Pages: pages, Warnings: warnings}, nil
			}
		}
	}

	renderCtx, cancel := context.WithTimeout(ctx, previewRenderTimeout)
	defer cancel()

	tempDir, err := os.MkdirTemp("", "publikasi-preview-*")
	if err != nil {
		return PreviewPDFResult{}, fmt.Errorf("siapkan folder pratinjau: %w", err)
	}
	defer os.RemoveAll(tempDir)

	scriptPath := filepath.Join(tempDir, "idml_to_pdf.py")
	if err := os.WriteFile(scriptPath, []byte(idmlToPDFScript), 0o600); err != nil {
		return PreviewPDFResult{}, fmt.Errorf("siapkan skrip render: %w", err)
	}

	converter := resolveINDDConverter()
	python := resolvePreviewPython()
	soffice := resolveBinary("SOFFICE_BIN", "soffice", "")
	pdfunite := resolveBinary("PDFUNITE_BIN", "pdfunite", "")
	pdfinfo := resolveBinary("PDFINFO_BIN", "pdfinfo", "")

	type renderResult struct {
		pdfPath  string
		warnings []string
		err      error
	}
	results := make([]renderResult, len(templates))
	sem := make(chan struct{}, previewRenderWorkers)
	var wg sync.WaitGroup

	for index, tpl := range templates {
		wg.Add(1)
		go func(index int, tpl models.Template) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			pdf, warnings, err := r.renderTemplate(renderCtx, tempDir, scriptPath, python, converter, soffice, tpl, index, tables, overrides, images)
			if err == nil {
				if composed, composeErr := r.composeChapterPDF(renderCtx, tpl, pdf, tempDir, extras, deletions, duplicates); composeErr != nil {
					warnings = append(warnings, "halaman: "+composeErr.Error())
				} else {
					pdf = composed
				}
			}
			results[index] = renderResult{pdfPath: pdf, warnings: warnings, err: err}
		}(index, tpl)
	}
	wg.Wait()

	pdfs := make([]string, 0, len(templates))
	failures := make([]string, 0)
	rawWarnings := make([]string, 0)

	for index, result := range results {
		if result.err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", templates[index].FileName, result.err))
			continue
		}
		pdfs = append(pdfs, result.pdfPath)
		rawWarnings = append(rawWarnings, result.warnings...)
	}

	if len(pdfs) == 0 {
		if len(failures) > 0 {
			return PreviewPDFResult{}, fmt.Errorf("template belum dapat dirender: %s", strings.Join(failures, "; "))
		}
		return PreviewPDFResult{}, fmt.Errorf("tidak ada template yang dapat dirender menjadi PDF")
	}

	mergedPath := filepath.Join(tempDir, "publication.pdf")
	if len(pdfs) == 1 {
		if err := copyFile(pdfs[0], mergedPath); err != nil {
			return PreviewPDFResult{}, err
		}
	} else {
		if pdfunite == "" {
			return PreviewPDFResult{}, fmt.Errorf("pdfunite tidak tersedia untuk menggabungkan halaman template")
		}
		args := append(append([]string{}, pdfs...), mergedPath)
		if output, err := runCapture(renderCtx, pdfunite, args...); err != nil {
			return PreviewPDFResult{}, fmt.Errorf("gabungkan PDF: %v %s", err, trimCommandOutput(output))
		}
	}

	pages := 0
	if pdfinfo != "" {
		if output, _, err := runCaptureSplit(renderCtx, pdfinfo, mergedPath); err == nil {
			if match := pdfPagesRe.FindSubmatch(output); len(match) == 2 {
				pages, _ = strconv.Atoi(string(match[1]))
			}
		}
	}

	warnings := summarizeRenderWarnings(rawWarnings)
	for _, failure := range failures {
		warnings = append(warnings, failure)
	}
	warnings = uniqueStrings(warnings)
	sort.Strings(warnings)

	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return PreviewPDFResult{}, err
	}
	if err := copyFile(mergedPath, pdfPath); err != nil {
		return PreviewPDFResult{}, err
	}
	_ = os.WriteFile(sigPath, []byte(signature), 0o600)
	_ = os.WriteFile(pagesPath, []byte(strconv.Itoa(pages)), 0o600)
	writeWarnings(warnPath, warnings)

	rel := filepath.ToSlash(filepath.Join("previews", projectID+".pdf"))
	return PreviewPDFResult{RelPath: rel, URL: r.Storage.URL(r.BaseURL, rel), Pages: pages, Warnings: warnings}, nil
}

func summarizeRenderWarnings(items []string) []string {
	missingFonts := false
	missingImages := 0
	overset := 0
	missingLinks := 0
	warnings := make([]string, 0)

	for _, warning := range items {
		switch {
		case warning == "missing-fonts":
			missingFonts = true
		case strings.HasPrefix(warning, "missing-images:"):
			if n, err := strconv.Atoi(strings.TrimPrefix(warning, "missing-images:")); err == nil {
				missingImages += n
			}
		case strings.HasPrefix(warning, "overset:"):
			if n, err := strconv.Atoi(strings.TrimPrefix(warning, "overset:")); err == nil {
				overset += n
			}
		case strings.HasPrefix(warning, "missing-links:"):
			if n, err := strconv.Atoi(strings.TrimPrefix(warning, "missing-links:")); err == nil {
				missingLinks += n
			}
		default:
			warnings = append(warnings, warning)
		}
	}

	if missingFonts {
		warnings = append(warnings, "Sebagian font template tidak tersedia; pratinjau memakai font pengganti.")
	}
	if missingImages > 0 {
		warnings = append(warnings, fmt.Sprintf("%d gambar tertaut tidak ditemukan saat merender.", missingImages))
	}
	if missingLinks > 0 {
		warnings = append(warnings, fmt.Sprintf("%d gambar/link template tidak ditemukan di folder link.", missingLinks))
	}
	if overset > 0 {
		warnings = append(warnings, fmt.Sprintf("%d blok teks melebihi bingkai pada hasil render.", overset))
	}
	return uniqueStrings(warnings)
}

// RenderChapter renders (or reuses) the PDF for one template/bab.
func (r *PreviewRenderer) RenderChapter(ctx context.Context, projectID string, tpl models.Template, tables []models.Table, overrides []models.ContentOverride, images []models.ImageOverride, extras []models.ExtraPage, deletions []models.PageDeletion, duplicates []models.PageDuplicate, force bool) (PreviewPDFResult, error) {
	lock := r.projectLock(projectID + ":" + tpl.ID)
	lock.Lock()
	defer lock.Unlock()

	cacheDir := filepath.Join(r.Storage.Root, "previews")
	pdfPath := filepath.Join(cacheDir, projectID+"-"+tpl.ID+".pdf")
	sigPath := pdfPath + ".sig"
	pagesPath := pdfPath + ".pages"
	warnPath := pdfPath + ".json"

	chapterTables := make([]models.Table, 0)
	for _, table := range tables {
		if table.SourceTemplateID == tpl.ID {
			chapterTables = append(chapterTables, table)
		}
	}
	chapterOverrides := make([]models.ContentOverride, 0)
	for _, item := range overrides {
		if item.TemplateID == tpl.ID {
			chapterOverrides = append(chapterOverrides, item)
		}
	}

	signature := previewSignature([]models.Template{tpl}, r.LinksDirs, chapterTables, chapterOverrides, images, extras, deletions, duplicates)
	if !force {
		if cachedSignature, err := os.ReadFile(sigPath); err == nil && strings.TrimSpace(string(cachedSignature)) == signature {
			if _, err := os.Stat(pdfPath); err == nil {
				pages, _ := strconv.Atoi(strings.TrimSpace(readFileString(pagesPath)))
				warnings := readWarnings(warnPath)
				rel := filepath.ToSlash(filepath.Join("previews", projectID+"-"+tpl.ID+".pdf"))
				return PreviewPDFResult{RelPath: rel, URL: r.Storage.URL(r.BaseURL, rel), Pages: pages, Warnings: warnings}, nil
			}
		}
	}

	renderCtx, cancel := context.WithTimeout(ctx, previewRenderTimeout)
	defer cancel()

	tempDir, err := os.MkdirTemp("", "publikasi-chapter-*")
	if err != nil {
		return PreviewPDFResult{}, fmt.Errorf("siapkan folder pratinjau bab: %w", err)
	}
	defer os.RemoveAll(tempDir)

	scriptPath := filepath.Join(tempDir, "idml_to_pdf.py")
	if err := os.WriteFile(scriptPath, []byte(idmlToPDFScript), 0o600); err != nil {
		return PreviewPDFResult{}, err
	}

	converter := resolveINDDConverter()
	python := resolvePreviewPython()
	soffice := resolveBinary("SOFFICE_BIN", "soffice", "")
	pdfinfo := resolveBinary("PDFINFO_BIN", "pdfinfo", "")

	pdf, rawWarnings, err := r.renderTemplate(renderCtx, tempDir, scriptPath, python, converter, soffice, tpl, 0, tables, overrides, images)
	if err != nil {
		return PreviewPDFResult{}, err
	}
	if composed, composeErr := r.composeChapterPDF(renderCtx, tpl, pdf, tempDir, extras, deletions, duplicates); composeErr != nil {
		rawWarnings = append(rawWarnings, "halaman: "+composeErr.Error())
	} else {
		pdf = composed
	}

	pages := 0
	if pdfinfo != "" {
		if output, _, err := runCaptureSplit(renderCtx, pdfinfo, pdf); err == nil {
			if match := pdfPagesRe.FindSubmatch(output); len(match) == 2 {
				pages, _ = strconv.Atoi(string(match[1]))
			}
		}
	}

	warnings := summarizeRenderWarnings(rawWarnings)
	sort.Strings(warnings)

	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return PreviewPDFResult{}, err
	}
	if err := copyFile(pdf, pdfPath); err != nil {
		return PreviewPDFResult{}, err
	}
	_ = os.WriteFile(sigPath, []byte(signature), 0o600)
	_ = os.WriteFile(pagesPath, []byte(strconv.Itoa(pages)), 0o600)
	writeWarnings(warnPath, warnings)

	rel := filepath.ToSlash(filepath.Join("previews", projectID+"-"+tpl.ID+".pdf"))
	return PreviewPDFResult{RelPath: rel, URL: r.Storage.URL(r.BaseURL, rel), Pages: pages, Warnings: warnings}, nil
}

func (r *PreviewRenderer) renderTemplate(
	ctx context.Context,
	tempDir, scriptPath, python, converter, soffice string,
	tpl models.Template,
	index int,
	tables []models.Table,
	overrides []models.ContentOverride,
	images []models.ImageOverride,
) (string, []string, error) {
	ext := strings.ToLower(filepath.Ext(tpl.FileName))
	switch ext {
	case ".indd", ".idml":
		idml, previews, err := r.loadTemplateIDML(ctx, tpl, tempDir, index, converter)
		if err != nil {
			return "", nil, err
		}
		edited, err := r.applyTemplateEdits(idml, tpl, tables, overrides, images)
		if err != nil {
			return "", nil, err
		}
		editedPath := filepath.Join(tempDir, fmt.Sprintf("template-%d-edited.idml", index))
		if err := os.WriteFile(editedPath, edited, 0o600); err != nil {
			return "", nil, err
		}
		pdf, warnings, err := r.renderIDML(ctx, tempDir, scriptPath, python, editedPath, index, previews)
		if err == nil {
			return pdf, warnings, nil
		}
		originalPath := filepath.Join(tempDir, fmt.Sprintf("template-%d-original.idml", index))
		if writeErr := os.WriteFile(originalPath, idml, 0o600); writeErr == nil {
			if fallbackPDF, fallbackWarnings, fallbackErr := r.renderIDML(ctx, tempDir, scriptPath, python, originalPath, index, previews); fallbackErr == nil {
				log.Printf("render IDML cadangan berhasil untuk template %s; data edit dilewati", tpl.ID)
				return fallbackPDF, append(fallbackWarnings, "data edit gagal dirender; pratinjau memakai template asli"), nil
			}
		}
		return "", nil, err
	case ".docx":
		if soffice == "" {
			return "", nil, fmt.Errorf("LibreOffice (soffice) tidak tersedia")
		}
		data, err := r.Storage.Read(tpl.FilePath)
		if err != nil {
			return "", nil, err
		}
		overrideMap := make(map[string]string)
		for _, item := range overrides {
			if item.TemplateID == tpl.ID && item.BlockKey != "" {
				overrideMap[item.BlockKey] = item.EditedText
			}
		}
		if len(overrideMap) > 0 {
			if patched, patchErr := ApplyDOCXOverrides(data, overrideMap); patchErr == nil {
				data = patched
			} else {
				log.Printf("patch teks DOCX %s gagal: %v", tpl.ID, patchErr)
			}
		}
		imageMap := make(map[string]string)
		for _, item := range images {
			if item.TemplateID != tpl.ID || item.ImageKey == "" || item.FilePath == "" {
				continue
			}
			if abs, err := r.Storage.Abs(item.FilePath); err == nil {
				imageMap[item.ImageKey] = abs
			}
		}
		if len(imageMap) > 0 {
			if patched, patchErr := ApplyDOCXImages(data, imageMap); patchErr == nil {
				data = patched
			} else {
				log.Printf("patch gambar DOCX %s gagal: %v", tpl.ID, patchErr)
			}
		}
		sourceTables := make([]models.Table, 0)
		for _, table := range tables {
			if table.SourceTemplateID == tpl.ID {
				sourceTables = append(sourceTables, table)
			}
		}
		if len(sourceTables) > 0 {
			base := strings.TrimSuffix(filepath.Base(tpl.FileName), filepath.Ext(tpl.FileName))
			if rows, rowsErr := parseDOCXTableRows(data); rowsErr == nil {
				extracted := buildExtractedTables(base, rows)
				contents := make([]models.TableContent, len(extracted))
				for i, item := range extracted {
					contents[i] = item.Content
					for _, table := range sourceTables {
						if table.SourceLabel != item.Name {
							continue
						}
						if content, decodeErr := models.Decode(table.ContentJSON); decodeErr == nil {
							contents[i] = content
						}
						break
					}
				}
				if patched, patchErr := ApplyDOCXTables(data, contents); patchErr == nil {
					data = patched
				} else {
					log.Printf("patch tabel DOCX %s gagal: %v", tpl.ID, patchErr)
				}
			}
		}
		input := filepath.Join(tempDir, fmt.Sprintf("template-%d.docx", index))
		if err := os.WriteFile(input, data, 0o600); err != nil {
			return "", nil, err
		}
		profile := filepath.ToSlash(filepath.Join(tempDir, fmt.Sprintf("lo-profile-%d", index)))
		if output, err := runCapture(ctx, soffice,
			"--headless", "--norestore", "--convert-to", "pdf",
			"--outdir", tempDir,
			"-env:UserInstallation=file://"+profile,
			input,
		); err != nil {
			return "", nil, fmt.Errorf("konversi docx: %v %s", err, trimCommandOutput(output))
		}
		output := filepath.Join(tempDir, fmt.Sprintf("template-%d.pdf", index))
		if _, err := os.Stat(output); err != nil {
			return "", nil, fmt.Errorf("hasil konversi docx tidak ditemukan")
		}
		return output, nil, nil
	default:
		return "", nil, fmt.Errorf("format %s tidak dirender ke PDF", strings.TrimPrefix(ext, "."))
	}
}

func (r *PreviewRenderer) loadTemplateIDML(ctx context.Context, tpl models.Template, tempDir string, index int, converter string) ([]byte, map[string]string, error) {
	ext := strings.ToLower(filepath.Ext(tpl.FileName))
	data, err := r.Storage.Read(tpl.FilePath)
	if err != nil {
		return nil, nil, err
	}
	if ext == ".idml" {
		return data, nil, nil
	}
	if ext != ".indd" {
		return nil, nil, fmt.Errorf("format %s bukan dokumen InDesign", strings.TrimPrefix(ext, "."))
	}

	input := filepath.Join(tempDir, fmt.Sprintf("template-%d.indd", index))
	if err := os.WriteFile(input, data, 0o600); err != nil {
		return nil, nil, err
	}

	if helper := resolveINDDPreviewHelper(); helper != "" {
		prefix := filepath.Join(tempDir, fmt.Sprintf("template-%d", index))
		if _, stderr, err := runCaptureSplit(ctx, helper, input, prefix); err == nil {
			idml, err := os.ReadFile(prefix + ".idml")
			if err != nil {
				return nil, nil, err
			}
			return idml, loadPreviewMap(prefix + ".previews.json"), nil
		} else if converter == "" {
			return nil, nil, fmt.Errorf("konversi indd: %v %s", err, trimCommandOutput(stderr))
		}
	}

	if converter == "" {
		return nil, nil, fmt.Errorf("konverter indd belum terpasang")
	}
	idmlPath := filepath.Join(tempDir, fmt.Sprintf("template-%d.idml", index))
	if output, err := runCapture(ctx, converter, "convert", input, idmlPath); err != nil {
		return nil, nil, fmt.Errorf("konversi indd: %v %s", err, trimCommandOutput(output))
	}
	idml, err := os.ReadFile(idmlPath)
	if err != nil {
		return nil, nil, err
	}
	return idml, nil, nil
}

func (r *PreviewRenderer) applyTemplateEdits(idml []byte, tpl models.Template, tables []models.Table, overrides []models.ContentOverride, images []models.ImageOverride) ([]byte, error) {
	overrideMap := make(map[string]string)
	for _, item := range overrides {
		if item.TemplateID == tpl.ID && item.BlockKey != "" {
			overrideMap[item.BlockKey] = item.EditedText
		}
	}
	if len(overrideMap) > 0 {
		patched, err := ApplyIDMLOverrides(idml, overrideMap)
		if err != nil {
			return nil, err
		}
		idml = patched
	}

	sourceTables := make([]models.Table, 0)
	for _, table := range tables {
		if table.SourceTemplateID == tpl.ID {
			sourceTables = append(sourceTables, table)
		}
	}
	if len(sourceTables) > 0 {
		base := strings.TrimSuffix(filepath.Base(tpl.FileName), filepath.Ext(tpl.FileName))
		if rows, err := parseIDMLTableRows(idml); err == nil {
			extracted := buildExtractedTables(base, rows)
			contents := make([]models.TableContent, len(extracted))
			for i, item := range extracted {
				contents[i] = item.Content
				for _, table := range sourceTables {
					if table.SourceLabel != item.Name {
						continue
					}
					if content, err := models.Decode(table.ContentJSON); err == nil {
						contents[i] = content
					}
					break
				}
			}
			if patched, err := ApplyIDMLTables(idml, contents); err == nil {
				idml = patched
			}
		}
	}

	imageMap := make(map[string]string)
	for _, item := range images {
		if item.TemplateID != tpl.ID || item.ImageKey == "" || item.FilePath == "" {
			continue
		}
		abs, err := r.Storage.Abs(item.FilePath)
		if err != nil {
			continue
		}
		imageMap[item.ImageKey] = abs
	}
	if len(imageMap) > 0 {
		if patched, err := ApplyImageOverrides(idml, imageMap); err == nil {
			idml = patched
		}
	}
	return idml, nil
}

func (r *PreviewRenderer) renderIDML(ctx context.Context, tempDir, scriptPath, python, idmlPath string, index int, previews map[string]string) (string, []string, error) {
	if python == "" {
		return "", nil, fmt.Errorf("Python dengan paket coreidml tidak tersedia")
	}
	data, err := os.ReadFile(idmlPath)
	if err != nil {
		return "", nil, err
	}
	patched, missingLinks, err := rewriteIDMLLinks(data, r.LinksDirs, previews)
	if err != nil {
		return "", nil, fmt.Errorf("siapkan link IDML: %w", err)
	}
	if fitted, err := r.fitPDFLinks(patched, filepath.Join(r.Storage.Root, "previews", "fitted")); err == nil {
		patched = fitted
	}
	patchedPath := filepath.Join(tempDir, fmt.Sprintf("template-%d-linked.idml", index))
	if err := os.WriteFile(patchedPath, patched, 0o600); err != nil {
		return "", nil, err
	}
	if debugDir := strings.TrimSpace(os.Getenv("PREVIEW_DEBUG_DIR")); debugDir != "" {
		if err := os.MkdirAll(debugDir, 0o755); err == nil {
			_ = os.WriteFile(filepath.Join(debugDir, fmt.Sprintf("template-%d-%d.idml", index, len(patched))), patched, 0o644)
		}
	}

	pdfPath := filepath.Join(tempDir, fmt.Sprintf("template-%d.pdf", index))
	fontDirs := strings.TrimSpace(os.Getenv("PREVIEW_FONTS_DIR"))
	stdout, stderr, err := runCaptureSplit(ctx, python, scriptPath, patchedPath, pdfPath, fontDirs)
	if err != nil {
		full := strings.TrimSpace(string(append(stdout, stderr...)))
		log.Printf("render IDML %s gagal: %v\n%s", filepath.Base(patchedPath), err, full)
		failedDir := filepath.Join(r.Storage.Root, "previews", "failed")
		if mkErr := os.MkdirAll(failedDir, 0o755); mkErr == nil {
			base := fmt.Sprintf("%s-%s", strings.TrimSuffix(filepath.Base(patchedPath), ".idml"), time.Now().Format("20060102-150405"))
			if copyFile(patchedPath, filepath.Join(failedDir, base+".idml")) == nil {
				_ = os.WriteFile(filepath.Join(failedDir, base+".log"), []byte(full), 0o644)
				log.Printf("artefak render gagal disimpan: /files/previews/failed/%s.idml dan .log", base)
			}
		}
		return "", nil, fmt.Errorf("render IDML: %v %s", err, trimCommandOutput(append(stdout, stderr...)))
	}

	warnings := make([]string, 0)
	var report struct {
		MissingFonts  int      `json:"missing_fonts"`
		MissingImages []string `json:"missing_images"`
		Overset       int      `json:"overset"`
	}
	if json.Unmarshal(stdout, &report) == nil {
		if report.MissingFonts > 0 {
			warnings = append(warnings, "missing-fonts")
		}
		if len(report.MissingImages) > 0 {
			warnings = append(warnings, fmt.Sprintf("missing-images:%d", len(report.MissingImages)))
		}
		if report.Overset > 0 {
			warnings = append(warnings, fmt.Sprintf("overset:%d", report.Overset))
		}
	}
	if len(missingLinks) > 0 {
		warnings = append(warnings, fmt.Sprintf("missing-links:%d", len(missingLinks)))
	}
	return pdfPath, warnings, nil
}

func previewSignature(templates []models.Template, linksDirs []string, tables []models.Table, overrides []models.ContentOverride, images []models.ImageOverride, extras []models.ExtraPage, deletions []models.PageDeletion, duplicates []models.PageDuplicate) string {
	h := sha256.New()
	for _, tpl := range templates {
		fmt.Fprintf(h, "%s|%s|%d|%d|%s\n", tpl.ID, tpl.FilePath, tpl.FileSize, tpl.SortOrder, tpl.CreatedAt)
	}
	fmt.Fprintf(h, "links=%s\n", strings.Join(linksDirs, string(os.PathListSeparator)))
	fmt.Fprintf(h, "fonts=%s\n", strings.TrimSpace(os.Getenv("PREVIEW_FONTS_DIR")))
	fmt.Fprintf(h, "render=v%d\n", previewRenderVersion)
	for _, table := range tables {
		if table.SourceTemplateID == "" {
			continue
		}
		fmt.Fprintf(h, "table|%s|%s|%s|%s\n", table.ID, table.SourceTemplateID, table.SourceLabel, contentHash(table.ContentJSON))
	}
	for _, item := range overrides {
		fmt.Fprintf(h, "override|%s|%s|%s\n", item.TemplateID, item.BlockKey, item.EditedText)
	}
	for _, item := range images {
		fmt.Fprintf(h, "image|%s|%s|%s|%s\n", item.TemplateID, item.ImageKey, item.FilePath, item.Source)
	}
	for _, item := range extras {
		fmt.Fprintf(h, "extra|%s|%s|%s|%s|%s|%d|%d\n", item.TemplateID, item.ID, item.Title, item.Side, contentHash(item.Content), item.SortOrder, item.AfterPage)
	}
	for _, item := range deletions {
		fmt.Fprintf(h, "page_delete|%s|%d\n", item.TemplateID, item.PageIndex)
	}
	for _, item := range duplicates {
		fmt.Fprintf(h, "page_dup|%s|%d|%d|%d\n", item.TemplateID, item.SourcePage, item.AfterPage, item.SortOrder)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func contentHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// rewriteIDMLLinks points missing file:// links at local copies found in the
// configured link folders. When the linked file is unavailable, the preview
// embedded in the .indd (indexed by the parent page item) is used instead.
func rewriteIDMLLinks(data []byte, linksDirs []string, previews map[string]string) ([]byte, []string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, fmt.Errorf("buka IDML: %w", err)
	}

	missing := make(map[string]bool)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	for _, entry := range zr.File {
		rc, err := entry.Open()
		if err != nil {
			return nil, nil, err
		}
		content, err := io.ReadAll(io.LimitReader(rc, previewMaxEntryBytes))
		rc.Close()
		if err != nil {
			return nil, nil, err
		}

		if strings.HasSuffix(strings.ToLower(entry.Name), ".xml") {
			text := replaceLocalLinks(string(content), linksDirs, missing)
			if len(previews) > 0 {
				var fixed map[string]bool
				text, fixed = applyPreviewLinks(text, previews)
				for name := range fixed {
					delete(missing, name)
				}
			}
			// Remove characters that are illegal in XML 1.0 (for example 0x0B
			// from pasted Excel cells). coreidml otherwise rejects the whole
			// story instead of skipping the bad character.
			content = []byte(sanitizeXMLText(text))
		}

		writer, err := zw.Create(entry.Name)
		if err != nil {
			return nil, nil, err
		}
		if _, err := writer.Write(content); err != nil {
			return nil, nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, nil, err
	}

	names := make([]string, 0, len(missing))
	for name := range missing {
		names = append(names, name)
	}
	sort.Strings(names)
	return buf.Bytes(), names, nil
}

func replaceLocalLinks(text string, linksDirs []string, missing map[string]bool) string {
	return linkURIRe.ReplaceAllStringFunc(text, func(match string) string {
		sub := linkURIRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		if uriPointsToExistingFile(sub[1]) {
			return match
		}
		name := localLinkName(sub[1])
		if name == "" {
			return match
		}
		for _, dir := range linksDirs {
			candidate := filepath.Join(dir, name)
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				local := (&url.URL{Scheme: "file", Path: candidate}).String()
				return `LinkResourceURI="` + local + `"`
			}
		}
		missing[name] = true
		return match
	})
}

func applyPreviewLinks(text string, previews map[string]string) (string, map[string]bool) {
	fixed := make(map[string]bool)
	result := pageItemBlockRe.ReplaceAllStringFunc(text, func(block string) string {
		sub := pageItemBlockRe.FindStringSubmatch(block)
		if len(sub) < 5 {
			return block
		}
		self := selfAttrRe.FindStringSubmatch(sub[2])
		if len(self) < 2 {
			return block
		}
		preview := previews[self[1]]
		if preview == "" {
			return block
		}

		changed := false
		body := linkURIRe.ReplaceAllStringFunc(sub[3], func(match string) string {
			link := linkURIRe.FindStringSubmatch(match)
			if len(link) < 2 || uriPointsToExistingFile(link[1]) {
				return match
			}
			if name := localLinkName(link[1]); name != "" {
				fixed[name] = true
			}
			local := (&url.URL{Scheme: "file", Path: preview}).String()
			changed = true
			return `LinkResourceURI="` + local + `"`
		})
		if !changed {
			return block
		}
		return "<" + sub[1] + sub[2] + ">" + body + "</" + sub[4] + ">"
	})
	return result, fixed
}

func localLinkName(uriStr string) string {
	parsed, err := url.Parse(uriStr)
	if err != nil || parsed.Scheme != "file" {
		return ""
	}
	raw := parsed.Path
	if raw == "" && parsed.Opaque != "" {
		raw = parsed.Opaque
	}
	name := path.Base(strings.TrimSuffix(raw, "/"))
	if name == "" || name == "." || name == "/" {
		return ""
	}
	if unescaped, err := url.PathUnescape(name); err == nil {
		name = unescaped
	}
	return name
}

func uriPointsToExistingFile(uriStr string) bool {
	parsed, err := url.Parse(uriStr)
	if err != nil || parsed.Scheme != "file" {
		return false
	}
	p := parsed.Path
	if p == "" && parsed.Opaque != "" {
		p = parsed.Opaque
	}
	if p == "" {
		return false
	}
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func resolveINDDPreviewHelper() string {
	if value := strings.TrimSpace(os.Getenv("INDD_PREVIEW_BIN")); value != "" {
		if info, err := os.Stat(value); err == nil && !info.IsDir() {
			if abs, err := filepath.Abs(value); err == nil {
				return abs
			}
			return value
		}
		if found, err := exec.LookPath(value); err == nil {
			return found
		}
	}
	if exe, err := os.Executable(); err == nil {
		base := filepath.Dir(exe)
		for _, candidate := range []string{
			filepath.Join(base, "indd-preview"),
			filepath.Join(base, "bin", "indd-preview"),
			filepath.Join(base, "..", "bin", "indd-preview"),
		} {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				if abs, err := filepath.Abs(candidate); err == nil {
					return abs
				}
				return candidate
			}
		}
	}
	if found, err := exec.LookPath("indd-preview"); err == nil {
		return found
	}
	return ""
}

func loadPreviewMap(path string) map[string]string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var file struct {
		Previews []struct {
			Graphics []string `json:"graphics"`
			File     string   `json:"file"`
		} `json:"previews"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil
	}
	result := make(map[string]string)
	for _, preview := range file.Previews {
		if preview.File == "" {
			continue
		}
		for _, graphic := range preview.Graphics {
			if graphic != "" {
				result[graphic] = preview.File
			}
		}
	}
	return result
}

func resolvePreviewPython() string {
	if value := strings.TrimSpace(os.Getenv("PREVIEW_PYTHON")); value != "" {
		if info, err := os.Stat(value); err == nil && !info.IsDir() {
			if abs, err := filepath.Abs(value); err == nil {
				return abs
			}
			return value
		}
		if found, err := exec.LookPath(value); err == nil {
			return found
		}
	}
	if exe, err := os.Executable(); err == nil {
		base := filepath.Dir(exe)
		for _, candidate := range []string{
			filepath.Join(base, "pyvenv", "bin", "python"),
			filepath.Join(base, "bin", "python"),
		} {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate
			}
		}
	}
	for _, name := range []string{"python3", "python"} {
		if found, err := exec.LookPath(name); err == nil {
			return found
		}
	}
	return ""
}

func resolveBinary(envName, name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
		if info, err := os.Stat(value); err == nil && !info.IsDir() {
			return value
		}
		if found, err := exec.LookPath(value); err == nil {
			return found
		}
	}
	if found, err := exec.LookPath(name); err == nil {
		return found
	}
	return fallback
}

func runCapture(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.CombinedOutput()
}

func runCaptureSplit(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	return stdout, stderr.Bytes(), err
}

func trimCommandOutput(output []byte) string {
	text := strings.TrimSpace(string(output))
	if len(text) > 320 {
		text = text[:320] + "…"
	}
	return text
}

func copyFile(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func readFileString(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func readWarnings(path string) []string {
	var warnings []string
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	if err := json.Unmarshal(data, &warnings); err != nil {
		return nil
	}
	return warnings
}

func writeWarnings(path string, warnings []string) {
	if warnings == nil {
		warnings = []string{}
	}
	data, err := json.Marshal(warnings)
	if err != nil {
		return
	}
	_ = os.WriteFile(path, data, 0o600)
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

// TemplateBlocks extracts editable paragraphs from one template.
func (r *PreviewRenderer) TemplateBlocks(ctx context.Context, tpl models.Template) ([]IDMLBlock, error) {
	ext := strings.ToLower(filepath.Ext(tpl.FileName))
	switch ext {
	case ".docx":
		data, err := r.Storage.Read(tpl.FilePath)
		if err != nil {
			return nil, err
		}
		return ExtractDOCXBlocks(data)
	case ".indd", ".idml":
	default:
		return []IDMLBlock{}, nil
	}

	tempDir, err := os.MkdirTemp("", "publikasi-blocks-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)

	idml, _, err := r.loadTemplateIDML(ctx, tpl, tempDir, 0, resolveINDDConverter())
	if err != nil {
		return nil, err
	}
	return ExtractIDMLBlocks(idml)
}

// TemplateImageSlots lists linked image slots in one template.
func (r *PreviewRenderer) TemplateImageSlots(ctx context.Context, tpl models.Template) ([]ImageSlot, error) {
	ext := strings.ToLower(filepath.Ext(tpl.FileName))
	switch ext {
	case ".docx":
		data, err := r.Storage.Read(tpl.FilePath)
		if err != nil {
			return nil, err
		}
		slots, err := ExtractDOCXImageSlots(data)
		if err != nil {
			return nil, err
		}
		relations, _ := docxImageRelations(data)
		for index := range slots {
			target := relations[strings.TrimPrefix(slots[index].Key, "docx:")]
			if target == "" {
				continue
			}
			media, readErr := readZipEntry(data, normalizeDOCXMedia(target))
			if readErr != nil {
				continue
			}
			slots[index].PreviewURL = r.cacheSlotPreviewBytes(tpl.ID, slots[index].Key, media, filepath.Ext(target))
		}
		return slots, nil
	case ".indd", ".idml":
	default:
		return []ImageSlot{}, nil
	}
	tempDir, err := os.MkdirTemp("", "publikasi-images-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	idml, previews, err := r.loadTemplateIDML(ctx, tpl, tempDir, 0, resolveINDDConverter())
	if err != nil {
		return nil, err
	}
	slots, err := ExtractImageSlots(idml)
	if err != nil {
		return nil, err
	}
	for index := range slots {
		source := ""
		for _, directory := range r.LinksDirs {
			candidate := filepath.Join(directory, slots[index].Name)
			if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
				source = candidate
				break
			}
		}
		if source == "" && previews != nil {
			source = previews[slots[index].Key]
		}
		if source != "" {
			slots[index].PreviewURL = r.cacheSlotPreview(tpl.ID, slots[index].Key, source)
		}
	}
	return slots, nil
}

// CoverPNG renders the first page of the front-cover template as a cached PNG.
func (r *PreviewRenderer) CoverPNG(ctx context.Context, projectID string, tpl models.Template, tables []models.Table, overrides []models.ContentOverride, images []models.ImageOverride, extras []models.ExtraPage, deletions []models.PageDeletion, duplicates []models.PageDuplicate) (string, error) {
	if _, err := r.RenderChapter(ctx, projectID, tpl, tables, overrides, images, extras, deletions, duplicates, false); err != nil {
		return "", err
	}
	pdfPath := filepath.Join(r.Storage.Root, "previews", projectID+"-"+tpl.ID+".pdf")
	coverDir := filepath.Join(r.Storage.Root, "previews", "covers")
	if err := os.MkdirAll(coverDir, 0o755); err != nil {
		return "", err
	}
	pngPath := filepath.Join(coverDir, projectID+".png")

	pdfInfo, err := os.Stat(pdfPath)
	if err != nil {
		return "", err
	}
	if pngInfo, err := os.Stat(pngPath); err == nil && !pngInfo.ModTime().Before(pdfInfo.ModTime()) {
		return pngPath, nil
	}
	pdftoppm := resolveBinary("PDFTOPPM_BIN", "pdftoppm", "")
	if pdftoppm == "" {
		return "", fmt.Errorf("pdftoppm tidak tersedia")
	}
	prefix := strings.TrimSuffix(pngPath, ".png")
	output, err := runCapture(ctx, pdftoppm, "-png", "-r", "120", "-f", "1", "-l", "1", "-singlefile", pdfPath, prefix)
	if err != nil {
		return "", fmt.Errorf("render cover: %v %s", err, trimCommandOutput(output))
	}
	if _, err := os.Stat(pngPath); err != nil {
		return "", err
	}
	return pngPath, nil
}

// TemplatePageCount returns the number of content pages in a template.
func (r *PreviewRenderer) TemplatePageCount(ctx context.Context, tpl models.Template) (int, error) {
	ext := strings.ToLower(filepath.Ext(tpl.FileName))
	if ext != ".indd" && ext != ".idml" {
		return 0, nil
	}
	tempDir, err := os.MkdirTemp("", "publikasi-pagecount-*")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(tempDir)
	idml, _, err := r.loadTemplateIDML(ctx, tpl, tempDir, 0, resolveINDDConverter())
	if err != nil {
		return 0, err
	}
	zr, err := zip.NewReader(bytes.NewReader(idml), int64(len(idml)))
	if err != nil {
		return 0, err
	}
	count := 0
	for _, entry := range zr.File {
		if !strings.HasPrefix(entry.Name, "Spreads/") || !strings.HasSuffix(strings.ToLower(entry.Name), ".xml") {
			continue
		}
		rc, err := entry.Open()
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(rc, previewMaxEntryBytes))
		rc.Close()
		if err != nil {
			continue
		}
		count += len(pageTagRe.FindAllString(string(raw), -1))
	}
	return count, nil
}
