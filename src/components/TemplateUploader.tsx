import { useEffect, useRef, useState, type DragEvent, type ChangeEvent } from 'react'
import { ArrowDown, ArrowRight, Check, ChevronDown, FileArchive, FileText, GripVertical, Layers2, LoaderCircle, Plus, RefreshCw, ShieldCheck, Trash2, UploadCloud, X } from 'lucide-react'
import { api } from '../lib/api'
import { errorMessage, formatBytes } from '../lib/format'
import type { Project, Template } from '../types'

const MAX_FILE_BYTES = 200 * 1024 * 1024
const ACCEPTED_EXTENSIONS = ['.docx', '.idml', '.indd', '.zip']

type TemplateUploaderProps = {
  project: Project
  onChanged: () => void
  onNext: () => void
}

function extensionOf(template: Template): string {
  const ext = template.file_type || template.file_name.slice(template.file_name.lastIndexOf('.'))
  return ext.startsWith('.') ? ext.toLowerCase() : `.${ext.toLowerCase()}`
}

export default function TemplateUploader({ project, onChanged, onNext }: TemplateUploaderProps) {
  const [templates, setTemplates] = useState<Template[]>([])
  const [loading, setLoading] = useState(true)
  const [uploading, setUploading] = useState(false)
  const [busyId, setBusyId] = useState<string | null>(null)
  const [isDragging, setIsDragging] = useState(false)
  const [draggedId, setDraggedId] = useState<string | null>(null)
  const [notice, setNotice] = useState('')
  const [noticeKind, setNoticeKind] = useState<'info' | 'warning'>('info')
  const fileInputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    let alive = true
    setLoading(true)
    api.listTemplates(project.id)
      .then((list) => { if (alive) setTemplates(list) })
      .catch((error) => { if (alive) showNotice(errorMessage(error), 'warning', 6000) })
      .finally(() => { if (alive) setLoading(false) })
    return () => { alive = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [project.id])

  function showNotice(message: string, kind: 'info' | 'warning' = 'info', timeout = 4000) {
    setNoticeKind(kind)
    setNotice(message)
    if (timeout > 0) window.setTimeout(() => setNotice((current) => current === message ? '' : current), timeout)
  }

  async function addFiles(fileList: FileList | File[]) {
    const files = Array.from(fileList)
    const accepted: File[] = []
    const rejected: string[] = []

    for (const file of files) {
      const extension = `.${file.name.split('.').pop()?.toLowerCase() ?? ''}`
      if (!ACCEPTED_EXTENSIONS.includes(extension)) {
        rejected.push(`${file.name}: format tidak didukung`)
      } else if (file.size > MAX_FILE_BYTES) {
        rejected.push(`${file.name}: melebihi 200 MB`)
      } else {
        accepted.push(file)
      }
    }

    if (!accepted.length) {
      showNotice(rejected.join(' · '), 'warning', 6000)
      return
    }

    setUploading(true)
    const created: Template[] = []
    const parts: string[] = []
    for (const file of accepted) {
      try {
        created.push(await api.uploadTemplate(project.id, file))
      } catch (error) {
        rejected.push(`${file.name}: ${errorMessage(error)}`)
      }
    }
    if (created.length) {
      setTemplates((current) => [...current, ...created])
      parts.push(`${created.length} template diunggah ke server.`)
      try {
        const result = await api.extractTables(project.id)
        if (result.created) parts.push(`${result.created} tabel dibaca dari template.`)
        if (result.messages.length) rejected.push(...result.messages)
      } catch (error) {
        rejected.push(`Tabel belum terbaca: ${errorMessage(error)}`)
      }
      onChanged()
    }
    if (rejected.length) parts.push(...rejected)
    showNotice(parts.join(' · '), rejected.length ? 'warning' : 'info', 7000)
    setUploading(false)
  }

  function handleInputChange(event: ChangeEvent<HTMLInputElement>) {
    if (event.currentTarget.files) void addFiles(event.currentTarget.files)
    event.currentTarget.value = ''
  }

  function handleDrop(event: DragEvent<HTMLDivElement>) {
    event.preventDefault()
    setIsDragging(false)
    if (event.dataTransfer.files.length) void addFiles(event.dataTransfer.files)
  }

  async function persistOrder(next: Template[]) {
    setTemplates(next)
    try {
      const saved = await api.reorderTemplates(project.id, next.map((template) => template.id))
      setTemplates(saved)
    } catch (error) {
      showNotice(errorMessage(error), 'warning', 6000)
      try {
        setTemplates(await api.listTemplates(project.id))
      } catch {
        // Keep the optimistic order when reloading also fails.
      }
    }
  }

  function moveTemplate(targetId: string) {
    if (!draggedId || draggedId === targetId) return
    const next = [...templates]
    const from = next.findIndex((item) => item.id === draggedId)
    const to = next.findIndex((item) => item.id === targetId)
    if (from < 0 || to < 0) return
    const [moved] = next.splice(from, 1)
    next.splice(to, 0, moved)
    setDraggedId(null)
    void persistOrder(next)
  }

  async function removeTemplate(template: Template) {
    setBusyId(template.id)
    try {
      await api.deleteTemplate(project.id, template.id)
      setTemplates((current) => current.filter((item) => item.id !== template.id))
      onChanged()
      showNotice(`“${template.file_name}” dihapus dari server.`)
    } catch (error) {
      showNotice(errorMessage(error), 'warning', 6000)
    } finally {
      setBusyId(null)
    }
  }

  return (
    <section className="page-content template-page">
      <div className="template-heading" data-animate><div><div className="eyebrow">RUANG KERJA <span>·</span> {project.title}</div><h1 className="page-title">Satu cerita, banyak <em>kanvas.</em></h1><p className="page-description">Satukan template Word, InDesign, dan paket desain dalam urutan yang Anda inginkan.</p></div><div className="template-step"><span className="step-complete"><Check size={11} /></span><span>1</span><i /><span>2</span><i /><span>3</span><small>Template</small></div></div>

      <div className="template-summary-strip" data-animate><div className="template-summary-icon"><Layers2 size={17} /></div><div><strong>{templates.length} template dalam komposisi</strong><small>Tabel di dalam DOCX, IDML, INDD, dan ZIP dibaca otomatis ke Data tabel.</small></div><div className="summary-divider" /><span className="summary-limit"><ShieldCheck size={13} /> Maks. 200 MB per file</span><button className="btn-primary" onClick={() => fileInputRef.current?.click()} disabled={uploading}>{uploading ? <><LoaderCircle size={14} className="spin" /> Mengunggah…</> : <><Plus size={14} /> Tambah template</>}</button></div>

      <div className={`template-dropzone ${isDragging ? 'dragging' : ''}`} onDragEnter={(event) => { event.preventDefault(); setIsDragging(true) }} onDragOver={(event) => event.preventDefault()} onDragLeave={(event) => { if (!event.currentTarget.contains(event.relatedTarget as Node)) setIsDragging(false) }} onDrop={handleDrop} data-animate>
        <input ref={fileInputRef} className="visually-hidden" type="file" accept=".docx,.idml,.indd,.zip" multiple onChange={handleInputChange} />
        <span className="dropzone-icon"><UploadCloud size={21} /></span><div><strong>{uploading ? 'Mengunggah ke server…' : 'Lepaskan template di sini'}</strong><span>atau <button onClick={() => fileInputRef.current?.click()} disabled={uploading}>pilih dari perangkat</button></span></div><small>DOCX, IDML, INDD, ZIP <i /> hingga 200 MB per file</small>
      </div>

      {notice && <div className={`template-notice ${noticeKind === 'warning' ? 'warning' : ''}`} role="status">{noticeKind === 'warning' ? <X size={14} /> : <Check size={14} />}{notice}<button onClick={() => setNotice('')} aria-label="Tutup pemberitahuan"><X size={13} /></button></div>}

      <div className="template-list-header" data-animate><div><h2 className="section-title">Urutan publikasi</h2><p className="section-caption">Template disatukan sesuai susunan dari atas ke bawah.</p></div><button className="btn-secondary template-sort-button" onClick={() => void persistOrder([...templates].reverse())} disabled={templates.length < 2}><RefreshCw size={12} /> Balik urutan</button></div>

      <div className="template-list" data-animate-stagger>
        {loading && <div className="empty-state">Memuat template dari server…</div>}
        {!loading && templates.map((template, index) => {
          const extension = extensionOf(template)
          return <article className={`template-row ${draggedId === template.id ? 'is-dragging' : ''}`} key={template.id} draggable onDragStart={() => setDraggedId(template.id)} onDragEnd={() => setDraggedId(null)} onDragOver={(event) => event.preventDefault()} onDrop={(event) => { event.preventDefault(); moveTemplate(template.id) }}>
            <div className="template-order">{String(index + 1).padStart(2, '0')}</div><button className="drag-handle" aria-label="Seret untuk mengurutkan"><GripVertical size={17} /></button><div className={`template-file-icon ${extension === '.indd' || extension === '.idml' ? 'indesign' : extension === '.zip' ? 'archive' : 'word'}`}>{extension === '.zip' ? <FileArchive size={18} /> : <FileText size={18} />}<small>{extension.replace('.', '').toUpperCase()}</small></div><div className="template-file-info"><strong>{template.file_name}</strong><span>{formatBytes(template.file_size)} <i /> tersimpan di server</span></div><span className="template-ready"><i /><span>{busyId === template.id ? 'Menghapus…' : 'Siap digabung'}</span><ChevronDown size={13} /></span><button className="template-remove" onClick={() => void removeTemplate(template)} disabled={busyId === template.id} aria-label={`Hapus ${template.file_name}`}>{busyId === template.id ? <LoaderCircle size={14} className="spin" /> : <Trash2 size={14} />}</button>
          </article>
        })}
        {!loading && !templates.length && <div className="empty-state">Belum ada template. Tambahkan file pertama untuk membangun publikasi.</div>}
      </div>

      <div className="template-footer"><div><span className="footer-check"><Check size={11} /></span><span>Urutan dapat diubah kapan saja sebelum publikasi dirender.</span></div><button className="btn-primary" disabled={!templates.length || loading || uploading} onClick={onNext}>Lanjut ke data tabel <ArrowRight size={14} /></button></div>
      <div className="template-footnote"><ArrowDown size={12} /> Klik dan seret kartu untuk mengubah urutan penggabungan template.</div>
    </section>
  )
}
