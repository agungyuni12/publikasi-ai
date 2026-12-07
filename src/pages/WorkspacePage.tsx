import { useCallback, useEffect, useRef, useState } from 'react'
import { AlertCircle, ArrowRight, BookOpen, ChevronLeft, ChevronRight, Eye, FileSpreadsheet, Layers2, LoaderCircle, Plus, RefreshCw, Search, Sparkles, WandSparkles, X } from 'lucide-react'
import ProjectCover from '../components/ProjectCover'
import { api } from '../lib/api'
import { errorMessage, progressForProject, relativeTime } from '../lib/format'
import { useGsapEntrance } from '../utils/animations'
import type { Project, TableDetail, TableSummary, User } from '../types'

export type WorkspaceView = 'projects' | 'templates' | 'tables' | 'ai' | 'preview'

type WorkspacePageProps = {
  user: User
  projects: Project[]
  activeProject: Project | null
  onOpenProject: (project: Project) => void
  onNavigate: (view: WorkspaceView) => void
  onRefreshProjects: (preferredId?: string) => void
}

type Notice = { kind: 'info' | 'warning'; message: string }

const WORKSPACE_TABLE_PAGE_SIZE = 6

export default function WorkspacePage({ user, projects, activeProject, onOpenProject, onNavigate, onRefreshProjects }: WorkspacePageProps) {
  const pageRef = useRef<HTMLDivElement>(null)
  useGsapEntrance(pageRef)

  const [tables, setTables] = useState<TableSummary[]>([])
  const [activeTableId, setActiveTableId] = useState<string | null>(null)
  const [detail, setDetail] = useState<TableDetail | null>(null)
  const [loadingTables, setLoadingTables] = useState(false)
  const [loadingDetail, setLoadingDetail] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [notice, setNotice] = useState<Notice | null>(null)
  const [tableQuery, setTableQuery] = useState('')
  const [tablePickerPage, setTablePickerPage] = useState(0)

  const loadTables = useCallback(async (preferredId?: string) => {
    if (!activeProject) {
      setTables([])
      setActiveTableId(null)
      setDetail(null)
      return
    }
    setLoadingTables(true)
    try {
      const list = await api.listTables(activeProject.id)
      setTables(list)
      const nextId = preferredId && list.some((table) => table.table_id === preferredId)
        ? preferredId
        : activeTableId && list.some((table) => table.table_id === activeTableId)
          ? activeTableId
          : list[0]?.table_id ?? null
      setActiveTableId(nextId)
      if (!nextId) {
        setDetail(null)
        return
      }
      setLoadingDetail(true)
      try {
        setDetail(await api.getTable(activeProject.id, nextId))
      } finally {
        setLoadingDetail(false)
      }
    } catch (error) {
      setNotice({ kind: 'warning', message: errorMessage(error) })
    } finally {
      setLoadingTables(false)
    }
  }, [activeProject, activeTableId])

  useEffect(() => {
    setNotice(null)
    void loadTables()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeProject?.id])

  async function selectTable(tableId: string) {
    if (!activeProject || tableId === activeTableId) return
    setActiveTableId(tableId)
    setLoadingDetail(true)
    try {
      setDetail(await api.getTable(activeProject.id, tableId))
    } catch (error) {
      setNotice({ kind: 'warning', message: errorMessage(error) })
    } finally {
      setLoadingDetail(false)
    }
  }

  async function syncFromTemplates() {
    if (!activeProject || syncing) return
    setSyncing(true)
    setNotice(null)
    try {
      const result = await api.extractTables(activeProject.id)
      setTables(result.tables)
      onRefreshProjects(activeProject.id)

      const first = result.tables[0]?.table_id ?? null
      setActiveTableId(first)
      if (first) {
        setLoadingDetail(true)
        try {
          setDetail(await api.getTable(activeProject.id, first))
        } finally {
          setLoadingDetail(false)
        }
      } else {
        setDetail(null)
      }

      const parts: string[] = []
      if (result.created) parts.push(`${result.created} tabel dibaca dari template.`)
      if (result.removed) parts.push(`${result.removed} tabel lama dibersihkan.`)
      if (!result.created && !result.removed) parts.push('Tidak ada tabel baru — semua tabel template sudah tersinkron.')
      if (result.messages.length) parts.push(result.messages.join(' · '))
      const warning = result.messages.length > 0
      setNotice({ kind: warning ? 'warning' : 'info', message: parts.join(' ') })
    } catch (error) {
      setNotice({ kind: 'warning', message: errorMessage(error) })
    } finally {
      setSyncing(false)
    }
  }

  const firstName = user.name.split(/\s+/)[0] || user.name
  const totalTemplates = projects.reduce((sum, project) => sum + project.template_count, 0)
  const totalTables = projects.reduce((sum, project) => sum + project.table_count, 0)
  const totalAssets = projects.reduce((sum, project) => sum + project.asset_count, 0)
  const recentProjects = [...projects]
    .sort((a, b) => new Date(b.updated_at).getTime() - new Date(a.updated_at).getTime())
    .slice(0, 3)
  const previewRows = detail ? detail.rows.slice(0, 5) : []
  const filteredWorkspaceTables = tables.filter((table) => table.title.toLowerCase().includes(tableQuery.trim().toLowerCase()))
  const workspaceTablePageCount = Math.max(1, Math.ceil(filteredWorkspaceTables.length / WORKSPACE_TABLE_PAGE_SIZE))
  const safeWorkspaceTablePage = Math.min(tablePickerPage, workspaceTablePageCount - 1)
  const visibleWorkspaceTables = filteredWorkspaceTables.slice(safeWorkspaceTablePage * WORKSPACE_TABLE_PAGE_SIZE, (safeWorkspaceTablePage + 1) * WORKSPACE_TABLE_PAGE_SIZE)
  const workspaceTableStart = filteredWorkspaceTables.length ? safeWorkspaceTablePage * WORKSPACE_TABLE_PAGE_SIZE + 1 : 0
  const workspaceTableEnd = Math.min((safeWorkspaceTablePage + 1) * WORKSPACE_TABLE_PAGE_SIZE, filteredWorkspaceTables.length)

  return (
    <div className="page-content workspace-page" ref={pageRef}>
      <section className="workspace-hero" data-animate>
        <div className="workspace-hero-copy">
          <div className="eyebrow"><Sparkles size={12} /> RUANG KERJA</div>
          <h1 className="welcome-title">Selamat datang,<br /><em>{firstName}.</em></h1>
          <p>Pantau publikasi aktif, baca tabel yang tersimpan di dalam template, dan lanjutkan pekerjaan dari satu tempat.</p>
          <div className="workspace-hero-actions">
            {activeProject ? (
              <>
                <button className="btn-primary" onClick={() => onNavigate('templates')}><Layers2 size={15} /> Buka template</button>
                <button className="btn-secondary" onClick={() => onNavigate('tables')}><FileSpreadsheet size={15} /> Data tabel</button>
              </>
            ) : (
              <button className="btn-primary" onClick={() => onNavigate('projects')}><Plus size={15} /> Buat publikasi pertama</button>
            )}
          </div>
        </div>

        <div className="workspace-active-card">
          <span className="eyebrow">PUBLIKASI AKTIF</span>
          {activeProject ? (
            <>
              <h2>{activeProject.title}</h2>
              <p>{activeProject.category}{activeProject.description ? ` · ${activeProject.description}` : ''}</p>
              <div className="workspace-active-meta">
                <span><Layers2 size={13} /> {activeProject.template_count} template</span>
                <span><FileSpreadsheet size={13} /> {activeProject.table_count} tabel</span>
                <span><Sparkles size={13} /> {activeProject.asset_count} aset</span>
              </div>
              <div className="progress-track"><i style={{ width: `${progressForProject(activeProject)}%` }} /></div>
              <div className="progress-caption"><span>Progres penyusunan</span><strong>{progressForProject(activeProject)}%</strong></div>
              <button className="btn-quiet" onClick={() => onNavigate('preview')}>Lihat pratinjau <ArrowRight size={13} /></button>
            </>
          ) : (
            <>
              <h2>Belum ada publikasi</h2>
              <p>Buat publikasi lalu unggah template agar tabel di dalamnya terbaca otomatis.</p>
              <button className="btn-primary" onClick={() => onNavigate('projects')}><Plus size={14} /> Buat publikasi</button>
            </>
          )}
        </div>
      </section>

      <section className="dashboard-stats workspace-stats" data-animate>
        <div className="stat-card"><span className="stat-icon stat-orange"><BookOpen size={16} /></span><div><span className="stat-value">{projects.length.toString().padStart(2, '0')}</span><span className="stat-label">Total publikasi</span></div><span className="stat-note">Tersimpan di server</span></div>
        <div className="stat-card"><span className="stat-icon stat-sage"><Layers2 size={16} /></span><div><span className="stat-value">{totalTemplates.toString().padStart(2, '0')}</span><span className="stat-label">Template aktif</span></div><span className="stat-note">Siap digabung</span></div>
        <div className="stat-card"><span className="stat-icon stat-gold"><FileSpreadsheet size={16} /></span><div><span className="stat-value">{totalTables.toString().padStart(2, '0')}</span><span className="stat-label">Data tabel</span></div><span className="stat-note">Dari template & impor</span></div>
        <div className="stat-card"><span className="stat-icon stat-blue"><Sparkles size={16} /></span><div><span className="stat-value">{totalAssets.toString().padStart(2, '0')}</span><span className="stat-label">Aset AI</span></div><span className="stat-note">Visual & ulasan</span></div>
      </section>

      <section className="workspace-grid" data-animate>
        <div className="workspace-main">
          <div className="card workspace-table-card">
            <div className="workspace-card-head">
              <div className="workspace-card-title">
                <span className="table-sheet-icon"><FileSpreadsheet size={16} /></span>
                <div><h2>Tabel dari template</h2><p>Baca tabel yang tertanam di file template publikasi aktif.</p></div>
              </div>
              <div className="workspace-card-actions">
                <button className="btn-secondary" onClick={() => void syncFromTemplates()} disabled={!activeProject || syncing}>
                  {syncing ? <LoaderCircle size={14} className="spin" /> : <RefreshCw size={14} />} Sinkronkan
                </button>
                <button className="btn-quiet" onClick={() => onNavigate('tables')} disabled={!activeProject}>Kelola <ArrowRight size={12} /></button>
              </div>
            </div>

            {notice && <div className={`workspace-notice ${notice.kind}`} role="status"><AlertCircle size={14} />{notice.message}<button onClick={() => setNotice(null)} aria-label="Tutup"><X size={13} /></button></div>}

            {!activeProject ? (
              <div className="empty-state">Pilih atau buat publikasi untuk membaca tabel dari template.</div>
            ) : loadingTables ? (
              <div className="empty-state"><LoaderCircle size={16} className="spin" /> Membaca data tabel…</div>
            ) : tables.length ? (
              <>
                <div className="workspace-table-picker">
                  <label className="workspace-table-search"><Search size={13} /><input value={tableQuery} onChange={(event) => { setTableQuery(event.target.value); setTablePickerPage(0) }} placeholder="Cari tabel..." /></label>
                  <div className="workspace-table-picker-grid">
                    {visibleWorkspaceTables.map((table) => (
                      <button key={table.table_id} className={table.table_id === activeTableId ? 'active' : ''} onClick={() => void selectTable(table.table_id)}>
                        <strong>{table.title}</strong><small>{table.row_count} baris · {table.columns.length} kolom</small>
                      </button>
                    ))}
                    {!visibleWorkspaceTables.length && <div className="workspace-table-picker-empty">{tables.length ? 'Tabel tidak ditemukan.' : 'Belum ada tabel.'}</div>}
                  </div>
                  <div className="workspace-table-picker-foot">
                    <button disabled={safeWorkspaceTablePage === 0} onClick={() => setTablePickerPage(safeWorkspaceTablePage - 1)} aria-label="Halaman tabel sebelumnya"><ChevronLeft size={13} /></button>
                    <span>{filteredWorkspaceTables.length ? `${workspaceTableStart}–${workspaceTableEnd} dari ${filteredWorkspaceTables.length}` : '0 tabel'}</span>
                    <button disabled={safeWorkspaceTablePage >= workspaceTablePageCount - 1} onClick={() => setTablePickerPage(safeWorkspaceTablePage + 1)} aria-label="Halaman tabel berikutnya"><ChevronRight size={13} /></button>
                  </div>
                </div>
                {loadingDetail ? (
                  <div className="empty-state"><LoaderCircle size={16} className="spin" /> Memuat tabel…</div>
                ) : detail ? (
                  <div className="workspace-table-preview">
                    <div className="workspace-table-preview-head">
                      <div><strong>{detail.title}</strong><span>{detail.headers.length} kolom · {detail.row_count} baris</span></div>
                      <button className="btn-quiet" onClick={() => onNavigate('tables')}>Edit data <ArrowRight size={12} /></button>
                    </div>
                    <div className="workspace-table-scroll">
                      <table>
                        <thead><tr>{detail.headers.map((header, index) => <th key={`${header}-${index}`}>{header}</th>)}</tr></thead>
                        <tbody>
                          {previewRows.length ? previewRows.map((row, rowIndex) => (
                            <tr key={rowIndex}>{detail.headers.map((_, cellIndex) => <td key={cellIndex}>{row[cellIndex] ?? ''}</td>)}</tr>
                          )) : <tr><td className="workspace-table-empty" colSpan={Math.max(1, detail.headers.length)}>Tabel belum memiliki baris data.</td></tr>}
                        </tbody>
                      </table>
                    </div>
                    {detail.row_count > previewRows.length && <p className="workspace-table-more">Menampilkan {previewRows.length} dari {detail.row_count} baris.</p>}
                  </div>
                ) : null}
              </>
            ) : (
              <div className="workspace-table-empty-state">
                <span className="workspace-empty-icon"><FileSpreadsheet size={22} /></span>
                <h3>Belum ada tabel yang terbaca</h3>
                <p>Tabel di dalam template <strong>.docx</strong>, <strong>.idml</strong>, <strong>.indd</strong>, atau <strong>.zip</strong> akan muncul di sini secara otomatis.</p>
                <button className="btn-primary" onClick={() => void syncFromTemplates()} disabled={syncing}>
                  {syncing ? <LoaderCircle size={14} className="spin" /> : <RefreshCw size={14} />} Baca dari template
                </button>
                <small>File <b>.indd</b> dikonversi otomatis ke .idml sebelum tabelnya dibaca.</small>
              </div>
            )}
          </div>
        </div>

        <aside className="workspace-side">
          <div className="card workspace-quick-card">
            <h2>Langkah berikutnya</h2>
            <div className="workspace-quick-list">
              <button onClick={() => onNavigate('templates')} disabled={!activeProject}><span className="stat-icon stat-sage"><Layers2 size={15} /></span><div><strong>Susun template</strong><small>Atur urutan file publikasi</small></div><ArrowRight size={13} /></button>
              <button onClick={() => onNavigate('tables')} disabled={!activeProject}><span className="stat-icon stat-gold"><FileSpreadsheet size={15} /></span><div><strong>Rapikan data tabel</strong><small>Edit hasil baca dari template</small></div><ArrowRight size={13} /></button>
              <button onClick={() => onNavigate('ai')} disabled={!activeProject}><span className="stat-icon stat-orange"><WandSparkles size={15} /></span><div><strong>Studio AI</strong><small>Buat visual dan ulasan</small></div><ArrowRight size={13} /></button>
              <button onClick={() => onNavigate('preview')} disabled={!activeProject}><span className="stat-icon stat-blue"><Eye size={15} /></span><div><strong>Pratinjau</strong><small>Periksa hasil sebelum ekspor</small></div><ArrowRight size={13} /></button>
            </div>
          </div>

          <div className="card workspace-recent-card">
            <div className="workspace-card-head">
              <div className="workspace-card-title"><div><h2>Publikasi terbaru</h2><p>Lanjutkan dari yang terakhir Anda sentuh.</p></div></div>
              <button className="btn-quiet" onClick={() => onNavigate('projects')}>Semua <ArrowRight size={12} /></button>
            </div>
            {recentProjects.length ? recentProjects.map((project, index) => (
              <button className="workspace-recent-item" key={project.id} onClick={() => onOpenProject(project)}>
                <span className="workspace-recent-cover"><ProjectCover project={project} index={index} coverUrl={`/api/projects/${project.id}/cover`} /></span>
                <span className="workspace-recent-copy">
                  <strong>{project.title}</strong>
                  <small>{project.template_count} template · {project.table_count} tabel · {relativeTime(project.updated_at)}</small>
                </span>
                <ArrowRight size={13} />
              </button>
            )) : <div className="empty-state">Belum ada publikasi.</div>}
          </div>
        </aside>
      </section>
    </div>
  )
}
