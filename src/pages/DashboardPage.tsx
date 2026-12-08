import { useState, type FormEvent } from 'react'
import { ArrowRight, Check, ChevronDown, Clock3, FilePlus2, LoaderCircle, MoreHorizontal, Plus, Search, Trash2, X } from 'lucide-react'
import ProjectCover from '../components/ProjectCover'
import type { Project } from '../types'
import { errorMessage, progressForProject, relativeTime } from '../lib/format'

type DashboardPageProps = {
  projects: Project[]
  onCreateProject: (input: { title: string; description: string; category: string }) => Promise<Project>
  onOpenProject: (project: Project) => void
  onDeleteProject: (project: Project) => Promise<void>
}

const categoryOptions = ['Laporan tahunan', 'Buletin', 'Jurnal riset', 'Publikasi instansi', 'Lainnya']

export default function DashboardPage({ projects, onCreateProject, onOpenProject, onDeleteProject }: DashboardPageProps) {
  const [isCreateOpen, setIsCreateOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [category, setCategory] = useState('Semua kategori')
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<Project | null>(null)
  const [deleting, setDeleting] = useState(false)

  const filteredProjects = projects.filter((project) => {
    const matchesQuery = project.title.toLowerCase().includes(query.toLowerCase())
    const matchesCategory = category === 'Semua kategori' || project.category === category
    return matchesQuery && matchesCategory
  })

  async function handleCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const formData = new FormData(event.currentTarget)
    const title = String(formData.get('title') ?? '').trim()
    const description = String(formData.get('description') ?? '').trim()
    const projectCategory = String(formData.get('category') ?? categoryOptions[0])
    if (!title) {
      setError('Nama publikasi wajib diisi.')
      return
    }

    setSaving(true)
    setError('')
    try {
      const project = await onCreateProject({ title, description, category: projectCategory })
      setIsCreateOpen(false)
      setNotice(`“${project.title}” berhasil dibuat dan tersimpan di server.`)
      window.setTimeout(() => setNotice(''), 3500)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function confirmDelete() {
    if (!deleteTarget || deleting) return
    setDeleting(true)
    setError('')
    try {
      await onDeleteProject(deleteTarget)
      setNotice(`“${deleteTarget.title}” berhasil dihapus.`)
      setDeleteTarget(null)
      window.setTimeout(() => setNotice(''), 3500)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setDeleting(false)
    }
  }

  return (
    <div className="page-content projects-page">
      <section className="projects-heading" data-animate>
        <div>
          <div className="eyebrow">PUSAT PUBLIKASI</div>
          <h1 className="page-title">Semua <em>publikasi.</em></h1>
          <p className="page-description">Semua cerita yang sedang Anda susun, lengkap dengan template, tabel, dan progresnya.</p>
        </div>
        <div className="projects-heading-actions">
          <span className="projects-count">{projects.length.toString().padStart(2, '0')} publikasi</span>
          <button className="btn-primary" onClick={() => { setError(''); setIsCreateOpen(true) }}><Plus size={15} /> Buat publikasi</button>
        </div>
      </section>

      {notice && <div className="dashboard-toast" role="status"><Check size={15} />{notice}<button onClick={() => setNotice('')} aria-label="Tutup pemberitahuan"><X size={14} /></button></div>}

      <div className="project-toolbar projects-toolbar" data-animate>
        <label className="search-box"><Search size={14} /><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Cari publikasi..." /></label>
        <label className="category-select"><select value={category} onChange={(event) => setCategory(event.target.value)}><option>Semua kategori</option>{categoryOptions.map((option) => <option key={option}>{option}</option>)}</select><ChevronDown size={13} /></label>
      </div>

      {filteredProjects.length ? (
        <div className="project-grid" data-animate-stagger>
          {filteredProjects.map((project, index) => (
            <article className="project-card" key={project.id}>
              <button className="project-cover-button" onClick={() => onOpenProject(project)} aria-label={`Buka ${project.title}`}>
                <ProjectCover project={project} index={index} coverUrl={`/api/projects/${project.id}/cover`} />
                <span className="cover-open"><ArrowRight size={15} /></span>
              </button>
              <div className="project-card-body">
                <div className="project-card-meta"><span>{project.category}</span><div className="project-card-actions"><button className="project-delete-button" onClick={() => { setError(''); setDeleteTarget(project) }} aria-label={`Hapus ${project.title}`} title="Hapus publikasi"><Trash2 size={14} /></button><button aria-label="Opsi publikasi"><MoreHorizontal size={17} /></button></div></div>
                <button className="project-title-button" onClick={() => onOpenProject(project)}>{project.title}</button>
                <div className="project-card-sub"><span><Clock3 size={11} /> {relativeTime(project.updated_at)}</span><span>{project.template_count} template · {project.table_count} tabel</span></div>
                <div className="progress-track"><i style={{ width: `${progressForProject(project)}%` }} /></div>
                <div className="progress-caption"><span>Progres penyusunan</span><strong>{progressForProject(project)}%</strong></div>
              </div>
            </article>
          ))}
        </div>
      ) : (
        <div className="empty-state" data-animate>
          {projects.length ? 'Tidak ada publikasi yang cocok. Coba ubah kata kunci atau kategori.' : 'Belum ada publikasi. Buat publikasi pertama Anda untuk mulai menyusun cerita.'}
        </div>
      )}

      {isCreateOpen && <div className="modal-backdrop" onMouseDown={(event) => { if (event.target === event.currentTarget) setIsCreateOpen(false) }}>
        <section className="modal-card create-project-modal" role="dialog" aria-modal="true" aria-labelledby="create-project-title">
          <div className="modal-header"><div><span className="eyebrow">LEMBAR BARU</span><h2 id="create-project-title" className="modal-title">Mari mulai sebuah cerita.</h2><p className="modal-copy">Tentukan ruangnya dulu. Detail publikasi bisa disempurnakan kapan saja.</p></div><button className="modal-close" onClick={() => setIsCreateOpen(false)} aria-label="Tutup"><X size={17} /></button></div>
          <form onSubmit={handleCreate} className="modal-body create-project-form">
            <label><span className="field-label">Nama publikasi <b>*</b></span><input className="input-field" name="title" maxLength={150} placeholder="Contoh: Laporan Tahunan 2026" required autoFocus /><small>Maksimal 150 karakter</small></label>
            <label><span className="field-label">Kategori publikasi</span><select className="select-field" name="category" defaultValue={categoryOptions[0]}>{categoryOptions.map((option) => <option key={option}>{option}</option>)}</select></label>
            <label><span className="field-label">Deskripsi <span>(opsional)</span></span><textarea className="textarea-field" name="description" placeholder="Ceritakan sedikit tentang publikasi ini..." /></label>
            {error && <div className="auth-notice" role="alert">{error}</div>}
            <div className="modal-footer"><button type="button" className="btn-secondary" onClick={() => setIsCreateOpen(false)}>Batal</button><button type="submit" className="btn-primary" disabled={saving}>{saving ? <><LoaderCircle size={14} className="spin" /> Menyimpan…</> : <><FilePlus2 size={14} /> Buat publikasi</>}</button></div>
          </form>
        </section>
      </div>}

      {deleteTarget && <div className="modal-backdrop" onMouseDown={(event) => { if (event.target === event.currentTarget && !deleting) setDeleteTarget(null) }}>
        <section className="modal-card confirm-delete-modal" role="alertdialog" aria-modal="true" aria-labelledby="delete-project-title">
          <div className="modal-header"><div><span className="eyebrow">HAPUS PUBLIKASI</span><h2 className="modal-title" id="delete-project-title">Hapus “{deleteTarget.title}”?</h2><p className="modal-copy">Semua template, tabel, gambar, dan hasil ekspor publikasi ini akan dihapus permanen.</p></div><button className="modal-close" onClick={() => setDeleteTarget(null)} disabled={deleting} aria-label="Tutup"><X size={16} /></button></div>
          <div className="modal-body">
            {error && <div className="auth-notice" role="alert">{error}</div>}
            <div className="modal-footer"><button className="btn-secondary" onClick={() => setDeleteTarget(null)} disabled={deleting}>Batal</button><button className="btn-primary danger-button" onClick={() => void confirmDelete()} disabled={deleting}>{deleting ? <><LoaderCircle size={14} className="spin" /> Menghapus…</> : <><Trash2 size={13} /> Hapus publikasi</>}</button></div>
          </div>
        </section>
      </div>}
    </div>
  )
}
