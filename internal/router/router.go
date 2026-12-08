package router

import (
	"database/sql"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alexedwards/scs/v2"

	"publikasi-ai/internal/config"
	"publikasi-ai/internal/handler"
	"publikasi-ai/internal/middleware"
	"publikasi-ai/internal/repository"
	"publikasi-ai/internal/service"
)

// New wires repositories, services, handlers, and middleware into a single
// http.Handler.
func New(cfg config.Config, db *sql.DB, sm *scs.SessionManager, storage *service.Storage, distDir string) http.Handler {
	users := repository.NewUserRepository(db)
	projects := repository.NewProjectRepository(db)
	templates := repository.NewTemplateRepository(db)
	tables := repository.NewTableRepository(db)
	assets := repository.NewAssetRepository(db)
	contents := repository.NewContentRepository(db)
	imageRepo := repository.NewImageRepository(db)
	extraRepo := repository.NewExtraRepository(db)
	pageRepo := repository.NewPageRepository(db)
	exports := repository.NewExportRepository(db)

	images := service.NewImageService(cfg.AIImageAPIURL, cfg.AIImageAPIKey, cfg.AIImageModel, storage)
	texts := service.NewTextService(cfg.AITextAPIURL, cfg.AITextAPIKey, cfg.AITextModel)
	layout := service.NewLayoutEngine(storage, cfg.PublicBaseURL)
	compiler := service.NewExportCompiler(storage, layout, cfg.PublicBaseURL)
	previewRenderer := service.NewPreviewRenderer(storage, cfg.PublicBaseURL, cfg.PreviewLinksDirs)

	authH := &handler.AuthHandler{Users: users, Sessions: sm}
	projectH := &handler.ProjectHandler{Projects: projects, Templates: templates, Assets: assets, Images: imageRepo, Storage: storage}
	templateH := &handler.TemplateHandler{Projects: projects, Templates: templates, Storage: storage, BaseURL: cfg.PublicBaseURL}
	tableH := &handler.TableHandler{Projects: projects, Templates: templates, Tables: tables, Storage: storage}
	aiH := &handler.AIHandler{Projects: projects, Tables: tables, Assets: assets, Images: images, Texts: texts, Storage: storage, BaseURL: cfg.PublicBaseURL}
	studioH := &handler.StudioHandler{Projects: projects, Templates: templates, Tables: tables, Overrides: contents, Images: imageRepo, Extras: extraRepo, Pages: pageRepo, Assets: assets, Storage: storage, PDF: previewRenderer, Texts: texts}
	coverH := &handler.CoverHandler{Projects: projects, Templates: templates, Tables: tables, Overrides: contents, Images: imageRepo, PDF: previewRenderer}
	chartH := &handler.ChartHandler{Projects: projects, Tables: tables, Assets: assets}
	previewH := &handler.PreviewHandler{Projects: projects, Templates: templates, Tables: tables, Assets: assets, Overrides: contents, Images: imageRepo, Extras: extraRepo, Pages: pageRepo, Layout: layout, PDF: previewRenderer}
	exportH := &handler.ExportHandler{Projects: projects, Templates: templates, Tables: tables, Assets: assets, Exports: exports, Compiler: compiler, Storage: storage, BaseURL: cfg.PublicBaseURL}
	healthH := &handler.HealthHandler{DB: db, StartedAt: time.Now()}

	mux := http.NewServeMux()
	auth := middleware.RequireAuth(sm)

	mux.HandleFunc("GET /health", healthH.Health)
	mux.HandleFunc("GET /api/health", healthH.Health)

	mux.HandleFunc("POST /api/auth/register", authH.Register)
	mux.HandleFunc("POST /api/auth/login", authH.Login)
	mux.Handle("POST /api/auth/logout", auth(http.HandlerFunc(authH.Logout)))
	mux.Handle("GET /api/auth/me", auth(http.HandlerFunc(authH.Me)))

	mux.Handle("POST /api/projects", auth(http.HandlerFunc(projectH.Create)))
	mux.Handle("GET /api/projects", auth(http.HandlerFunc(projectH.List)))
	mux.Handle("GET /api/projects/{id}", auth(http.HandlerFunc(projectH.Get)))
	mux.Handle("DELETE /api/projects/{id}", auth(http.HandlerFunc(projectH.Delete)))
	mux.Handle("GET /api/projects/{id}/cover", auth(http.HandlerFunc(coverH.Serve)))

	mux.Handle("GET /api/projects/{id}/templates", auth(http.HandlerFunc(templateH.List)))
	mux.Handle("POST /api/projects/{id}/templates", auth(http.HandlerFunc(templateH.Upload)))
	mux.Handle("POST /api/projects/{id}/templates/reorder", auth(http.HandlerFunc(templateH.Reorder)))
	mux.Handle("DELETE /api/projects/{id}/templates/{template_id}", auth(http.HandlerFunc(templateH.Delete)))

	mux.Handle("GET /api/projects/{id}/tables", auth(http.HandlerFunc(tableH.List)))
	mux.Handle("POST /api/projects/{id}/tables/import", auth(http.HandlerFunc(tableH.Import)))
	mux.Handle("POST /api/projects/{id}/tables/import-bulk", auth(http.HandlerFunc(tableH.ImportTemplates)))
	mux.Handle("GET /api/projects/{id}/tables/template", auth(http.HandlerFunc(tableH.DownloadTemplates)))
	mux.Handle("POST /api/projects/{id}/tables/extract-templates", auth(http.HandlerFunc(tableH.ExtractFromTemplates)))
	mux.Handle("GET /api/projects/{id}/tables/{table_id}", auth(http.HandlerFunc(tableH.Get)))
	mux.Handle("GET /api/projects/{id}/tables/{table_id}/template", auth(http.HandlerFunc(tableH.DownloadTemplate)))
	mux.Handle("POST /api/projects/{id}/tables/{table_id}/import", auth(http.HandlerFunc(tableH.ImportInto)))
	mux.Handle("PUT /api/projects/{id}/tables/{table_id}/cell", auth(http.HandlerFunc(tableH.UpdateCell)))
	mux.Handle("POST /api/projects/{id}/tables/{table_id}/rows", auth(http.HandlerFunc(tableH.AddRow)))
	mux.Handle("DELETE /api/projects/{id}/tables/{table_id}/rows/{row_index}", auth(http.HandlerFunc(tableH.DeleteRow)))

	mux.Handle("GET /api/projects/{id}/assets", auth(http.HandlerFunc(aiH.ListAssets)))
	mux.Handle("GET /api/projects/{id}/studio", auth(http.HandlerFunc(studioH.List)))
	mux.Handle("GET /api/projects/{id}/studio/{template_id}", auth(http.HandlerFunc(studioH.Get)))
	mux.Handle("PUT /api/projects/{id}/studio/{template_id}/blocks/{block_key}", auth(http.HandlerFunc(studioH.SaveBlock)))
	mux.Handle("DELETE /api/projects/{id}/studio/{template_id}/blocks/{block_key}", auth(http.HandlerFunc(studioH.ResetBlock)))
	mux.Handle("POST /api/projects/{id}/studio/{template_id}/blocks/{block_key}/ai", auth(http.HandlerFunc(studioH.GenerateBlock)))
	mux.Handle("GET /api/projects/{id}/studio/{template_id}/preview", auth(http.HandlerFunc(studioH.Preview)))
	mux.Handle("GET /api/projects/{id}/studio/{template_id}/layout", auth(http.HandlerFunc(studioH.Layout)))
	mux.Handle("POST /api/projects/{id}/studio/{template_id}/images/{image_key}", auth(http.HandlerFunc(studioH.SaveImage)))
	mux.Handle("PUT /api/projects/{id}/studio/{template_id}/images/{image_key}", auth(http.HandlerFunc(studioH.TransformImage)))
	mux.Handle("POST /api/projects/{id}/studio/{template_id}/extra-pages", auth(http.HandlerFunc(studioH.CreateExtraPage)))
	mux.Handle("PUT /api/projects/{id}/studio/{template_id}/extra-pages/{extra_id}", auth(http.HandlerFunc(studioH.UpdateExtraPage)))
	mux.Handle("DELETE /api/projects/{id}/studio/{template_id}/extra-pages/{extra_id}", auth(http.HandlerFunc(studioH.DeleteExtraPage)))
	mux.Handle("POST /api/projects/{id}/studio/{template_id}/pages/{page_index}/delete", auth(http.HandlerFunc(studioH.DeletePage)))
	mux.Handle("DELETE /api/projects/{id}/studio/{template_id}/pages/{page_index}/delete", auth(http.HandlerFunc(studioH.RestorePage)))
	mux.Handle("POST /api/projects/{id}/studio/{template_id}/pages/{page_index}/duplicate", auth(http.HandlerFunc(studioH.DuplicatePage)))
	mux.Handle("DELETE /api/projects/{id}/studio/{template_id}/pages/{page_index}/duplicate", auth(http.HandlerFunc(studioH.UndoDuplicatePage)))
	mux.Handle("DELETE /api/projects/{id}/studio/{template_id}/images/{image_key}", auth(http.HandlerFunc(studioH.ResetImage)))
	mux.Handle("POST /api/projects/{id}/ai/generate-image", auth(http.HandlerFunc(aiH.GenerateImage)))
	mux.Handle("POST /api/projects/{id}/ai/generate-summary", auth(http.HandlerFunc(aiH.GenerateSummary)))
	mux.Handle("POST /api/projects/{id}/charts", auth(http.HandlerFunc(chartH.Create)))

	mux.Handle("GET /api/projects/{id}/preview", auth(http.HandlerFunc(previewH.Render)))
	mux.Handle("POST /api/projects/{id}/export", auth(http.HandlerFunc(exportH.Create)))
	mux.Handle("GET /api/projects/{id}/exports", auth(http.HandlerFunc(exportH.List)))

	fileServer := http.FileServer(http.Dir(storage.Root))
	mux.Handle("GET /files/", withNoDirList(http.StripPrefix("/files/", fileServer)))

	mux.Handle("GET /", newSPAHandler(distDir))

	var h http.Handler = mux
	h = sm.LoadAndSave(h)
	h = middleware.CORS(cfg)(h)
	h = middleware.Recover(h)

	return withLogging(h)
}

func withNoDirList(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func newSPAHandler(distDir string) http.Handler {
	fs := http.FileServer(http.Dir(distDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/files/") {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"Endpoint tidak ditemukan.","details":[]}}`))
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"Resource tidak ditemukan.","details":[]}}`))
			return
		}

		cleanPath := filepath.Clean("/" + strings.TrimPrefix(r.URL.Path, "/"))
		target := filepath.Join(distDir, cleanPath)
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}

		index := filepath.Join(distDir, "index.html")
		if _, err := os.Stat(index); err == nil {
			http.ServeFile(w, r, index)
			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"message":"Backend publikasi aktif. Frontend SPA belum dibangun (dist/index.html tidak ditemukan).","docs":"/api/health"}`))
	})
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		if strings.HasPrefix(r.URL.Path, "/api/") && sw.status >= 400 {
			log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, sw.status, time.Since(start).Truncate(time.Millisecond))
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}
