import { useEffect, useMemo, useRef, useState } from 'react'
import { AlertCircle, ArrowDownToLine, BookOpen, Check, ChevronLeft, ChevronRight, CircleHelp, FileText, LayoutPanelLeft, LoaderCircle, Maximize2, Minus, MoreHorizontal, Plus, Printer, RotateCcw, Share2 } from 'lucide-react'
import ExportModal, { type ExportOptions } from './ExportModal'
import { api } from '../lib/api'
import { errorMessage } from '../lib/format'
import type { PreviewResult, Project } from '../types'

type PageLabel = { section: string; title: string }

function kindFor(label: PageLabel): string {
  const text = `${label.section} ${label.title}`.toLowerCase()
  if (text.includes('sampul') || text.includes('cover')) return 'cover'
  if (text.includes('grafik') || text.includes('visual')) return 'chart'
  if (text.includes('tabel') || text.includes('data')) return 'table'
  if (text.includes('ringkasan') || text.includes('ulasan')) return 'summary'
  return 'highlights'
}

export default function DocumentPreview({ project }: { project: Project }) {
  const [preview, setPreview] = useState<PreviewResult | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [refreshKey, setRefreshKey] = useState(0)
  const [activePage, setActivePage] = useState(0)
  const [zoom, setZoom] = useState(78)
  const [focusMode, setFocusMode] = useState(false)
  const [showThumbnails, setShowThumbnails] = useState(true)
  const [notice, setNotice] = useState('')
  const [isExportOpen, setIsExportOpen] = useState(false)
  const iframeRef = useRef<HTMLIFrameElement>(null)

  useEffect(() => {
    let alive = true
    setLoading(true)
    setError('')
    api.preview(project.id, refreshKey > 0)
      .then((result) => {
        if (!alive) return
        setPreview(result)
        setActivePage(0)
      })
      .catch((err) => { if (alive) setError(errorMessage(err)) })
      .finally(() => { if (alive) setLoading(false) })
    return () => { alive = false }
  }, [project.id, refreshKey])

  const pageLabels = useMemo<PageLabel[]>(() => {
    if (!preview || !preview.html_content) return []
    const doc = new DOMParser().parseFromString(preview.html_content, 'text/html')
    const sections = Array.from(doc.querySelectorAll('.pub-page'))
    return Array.from({ length: preview.total_pages }, (_, index) => {
      const element = sections[index]
      if (!element) return { section: `HALAMAN ${index + 1}`, title: `Bagian ${index + 1}` }
      const section = element.querySelector('.section-label, .cover-kicker, .divider span')?.textContent?.trim() || `HALAMAN ${index + 1}`
      const title = element.querySelector('h1, h2')?.textContent?.trim() || `Bagian ${index + 1}`
      return { section, title }
    })
  }, [preview])

  const totalPages = preview?.total_pages ?? 0
  const scale = zoom / 100

  function showNotice(message: string) {
    setNotice(message)
    window.setTimeout(() => setNotice((current) => current === message ? '' : current), 4000)
  }

  function goToPage(index: number) {
    if (!totalPages) return
    const next = Math.max(0, Math.min(totalPages - 1, index))
    setActivePage(next)
    const doc = iframeRef.current?.contentWindow?.document
    const page = doc?.querySelectorAll<HTMLElement>('.pub-page')[next]
    page?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }

  function changeZoom(amount: number) {
    setZoom((current) => Math.max(50, Math.min(115, current + amount)))
  }

  async function sharePreview() {
    try {
      await navigator.clipboard.writeText(window.location.href)
      showNotice('Tautan workspace disalin ke papan klip.')
    } catch {
      showNotice('Browser tidak mengizinkan penyalinan tautan.')
    }
  }

  function printPreview() {
    const win = iframeRef.current?.contentWindow
    if (win) win.print()
  }

  async function handleExport(options: ExportOptions) {
    const result = await api.exportProject(project.id, { export_format: options.format, quality: options.quality })
    setIsExportOpen(false)
    window.open(result.download_url, '_blank', 'noopener')
    showNotice(`File ${options.format.toUpperCase()} selesai dibuat oleh server.`)
  }

  if (loading) {
    return (
      <section className="page-content preview-page">
        <div className="empty-state"><LoaderCircle size={16} className="spin" /> Merender pratinjau dari template…</div>
      </section>
    )
  }

  if (error || !preview) {
    return (
      <section className="page-content preview-page">
        <div className="table-notice warning" role="alert"><AlertCircle size={14} /> {error || 'Pratinjau tidak tersedia.'}<button onClick={() => setRefreshKey((current) => current + 1)}>Coba lagi</button></div>
      </section>
    )
  }

  const pdfMode = preview.mode === 'pdf' && Boolean(preview.pdf_url)

  if (pdfMode) {
    return (
      <section className="page-content preview-page">
        <div className="preview-page-heading" data-animate>
          <div><div className="eyebrow">RUANG KERJA <span>·</span> {project.title}</div><h1 className="page-title">Persis seperti <em>template.</em></h1><p className="page-description">Pratinjau dirender langsung dari file template yang Anda unggah, lengkap dengan susunan halaman aslinya.</p></div>
          <div className="preview-heading-actions"><a className="btn-secondary" href={preview.pdf_url} target="_blank" rel="noreferrer"><ArrowDownToLine size={13} /> Buka PDF</a><button className="btn-secondary" onClick={() => setIsExportOpen(true)}>Ekspor lain</button><a className="btn-primary" href={preview.pdf_url} download={`${project.title}.pdf`}><ArrowDownToLine size={14} /> Unduh PDF</a></div>
        </div>

        {preview.warnings && preview.warnings.length > 0 && (
          <div className="preview-pdf-warnings" role="status"><AlertCircle size={14} /><div><strong>Catatan render</strong><ul>{preview.warnings.map((warning) => <li key={warning}>{warning}</li>)}</ul></div></div>
        )}

        <div className="preview-pdf-shell" data-animate>
          <div className="preview-pdf-toolbar">
            <span className="preview-document-name"><FileText size={14} /><strong>{project.title}</strong><i>·</i><small>{preview.total_pages} halaman · template asli</small></span>
            <span className="preview-pdf-badge"><Check size={12} /> Dirender dari {preview.total_pages} halaman template</span>
          </div>
          <div className="preview-pdf-canvas">
            <iframe title={`Pratinjau ${project.title}`} src={`${preview.pdf_url}#view=FitH&toolbar=0&navpanes=0`} />
          </div>
          <div className="preview-bottom-note"><span><Check size={12} /> Gunakan scroll dan kontrol PDF di dalam bingkai untuk melihat seluruh halaman</span><button onClick={() => setRefreshKey((current) => current + 1)}><RotateCcw size={12} /> Segarkan</button></div>
        </div>

        {notice && <div className="preview-notice" role="status"><Check size={14} />{notice}<button onClick={() => setNotice('')} aria-label="Tutup pemberitahuan">×</button></div>}
        <ExportModal open={isExportOpen} onClose={() => setIsExportOpen(false)} onConfirm={handleExport} projectTitle={project.title} />
      </section>
    )
  }

  return (
    <section className={`page-content preview-page ${focusMode ? 'preview-focus-mode' : ''}`}>
      <div className="preview-page-heading" data-animate><div><div className="eyebrow">RUANG KERJA <span>·</span> {project.title}</div><h1 className="page-title">Sebelum cerita <em>diterbitkan.</em></h1><p className="page-description">Tinjau susunan halaman, periksa angka, dan pastikan setiap detail terasa pas.</p></div><div className="preview-heading-actions"><button className="btn-secondary" onClick={() => setRefreshKey((current) => current + 1)}><RotateCcw size={13} /> Segarkan</button><button className="btn-primary" onClick={() => setIsExportOpen(true)}><ArrowDownToLine size={14} /> Unduh publikasi</button></div></div>

      {preview.warnings && preview.warnings.length > 0 && (
        <div className="preview-pdf-warnings" role="status"><AlertCircle size={14} /><div><strong>Catatan pratinjau</strong><ul>{preview.warnings.map((warning) => <li key={warning}>{warning}</li>)}</ul></div></div>
      )}

      <div className="preview-editor-shell" data-animate>
        {!focusMode && <aside className={`preview-pages-sidebar ${showThumbnails ? '' : 'collapsed'}`}><div className="preview-sidebar-header"><div><span className="eyebrow">SUSUNAN HALAMAN</span><strong>{totalPages} halaman</strong></div><button onClick={() => setShowThumbnails(false)} aria-label="Sembunyikan daftar halaman"><LayoutPanelLeft size={14} /></button></div><div className="preview-page-list">{pageLabels.map((label, index) => <button key={index} className={`preview-page-thumb-row ${activePage === index ? 'active' : ''}`} onClick={() => goToPage(index)}><span className={`page-thumb page-thumb-${kindFor(label)}`}><span /><i /><b /></span><span className="thumb-label"><small>{String(index + 1).padStart(2, '0')} · {label.section}</small><strong>{label.title}</strong></span><MoreHorizontal size={13} /></button>)}</div><div className="preview-sidebar-note"><BookOpen size={13} /><span>Rangkaian halaman<br /><strong>{totalPages ? `1–${totalPages} dari ${totalPages}` : 'Belum ada halaman'}</strong></span></div></aside>}

        <div className="preview-main-area"><div className="preview-toolbar"><div className="preview-toolbar-left">{!focusMode && !showThumbnails && <button className="preview-tool-button" aria-label="Tampilkan daftar halaman" onClick={() => setShowThumbnails(true)}><LayoutPanelLeft size={14} /></button>}<span className="preview-document-name"><FileText size={14} /><strong>{project.title}</strong><i>·</i> <small>Pratinjau dari server</small></span></div><div className="preview-toolbar-right"><button className="preview-tool-button" aria-label="Reset zoom" onClick={() => setZoom(78)}><RotateCcw size={13} /></button><div className="zoom-control"><button onClick={() => changeZoom(-5)} aria-label="Perkecil"><Minus size={13} /></button><span>{zoom}%</span><button onClick={() => changeZoom(5)} aria-label="Perbesar"><Plus size={13} /></button></div><button className={`preview-tool-button ${focusMode ? 'selected' : ''}`} onClick={() => setFocusMode(!focusMode)} aria-label={focusMode ? 'Keluar mode fokus' : 'Mode fokus'}><Maximize2 size={13} /></button><button className="preview-tool-button preview-share-button" aria-label="Bagikan pratinjau" onClick={() => void sharePreview()}><Share2 size={13} /></button><button className="preview-tool-button preview-print-button" aria-label="Cetak pratinjau" onClick={printPreview}><Printer size={13} /></button></div></div>

          <div className="preview-canvas-wrap"><div className="preview-canvas-label"><span><i /> PRATINJAU AKTIF</span><span>{pageLabels[activePage]?.section ?? 'HALAMAN'} <ChevronRight size={10} /> {String(activePage + 1).padStart(2, '0')}</span></div><div className="preview-canvas-scroll" onKeyDown={(event) => { if (event.key === 'ArrowRight') goToPage(activePage + 1); if (event.key === 'ArrowLeft') goToPage(activePage - 1) }} tabIndex={0} aria-label="Kanvas pratinjau publikasi, gunakan panah kiri dan kanan untuk berpindah halaman">
            <div className="preview-document-frame" style={{ width: `${Math.round(820 * scale)}px`, height: `${Math.round(1123 * scale)}px`, overflow: 'hidden' }}>
              <div style={{ width: '820px', height: '1123px', transform: `scale(${scale})`, transformOrigin: 'top left' }}>
                <iframe ref={iframeRef} title={`Pratinjau ${project.title}`} srcDoc={preview.html_content ?? ''} onLoad={() => goToPage(activePage)} style={{ display: 'block', width: '820px', height: '1123px', border: 0, background: '#fffaf4' }} />
              </div>
            </div>
          </div>
          <div className="preview-pagination"><button className="page-step-button" disabled={activePage === 0} onClick={() => goToPage(activePage - 1)}><ChevronLeft size={14} /> Sebelumnya</button><div className="page-pagination-center"><span>HALAMAN</span><strong>{String(activePage + 1).padStart(2, '0')}</strong><i>/</i><span>{String(totalPages).padStart(2, '0')}</span><input aria-label="Pilih halaman" type="range" min="0" max={Math.max(0, totalPages - 1)} value={activePage} onChange={(event) => goToPage(Number(event.target.value))} /></div><button className="page-step-button" disabled={activePage >= totalPages - 1} onClick={() => goToPage(activePage + 1)}>Berikutnya <ChevronRight size={14} /></button></div>
          </div>
          <div className="preview-bottom-note"><span><Check size={12} /> Pratinjau mengikuti data terbaru dari server</span><button onClick={() => showNotice('Gunakan navigasi halaman dan pengaturan zoom di atas.')}><CircleHelp size={12} /> Bantuan</button></div>
        </div>
      </div>
      {notice && <div className="preview-notice" role="status"><Check size={14} />{notice}<button onClick={() => setNotice('')} aria-label="Tutup pemberitahuan">×</button></div>}
      <ExportModal open={isExportOpen} onClose={() => setIsExportOpen(false)} onConfirm={handleExport} projectTitle={project.title} />
    </section>
  )
}
