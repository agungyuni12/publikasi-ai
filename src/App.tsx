import { useCallback, useEffect, useRef, useState } from 'react'
import { Bell, BookOpenText, ChevronRight, CircleHelp, FileSpreadsheet, Files, LayoutDashboard, LogOut, Sparkles, WandSparkles } from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import DashboardPage from './pages/DashboardPage'
import WorkspacePage from './pages/WorkspacePage'
import LoginPage from './pages/LoginPage'
import TemplateUploader from './components/TemplateUploader'
import TableEditor from './components/TableEditor'
import AIPanel from './components/AIPanel'
import DocumentPreview from './components/DocumentPreview'
import { useGsapEntrance } from './utils/animations'
import { api } from './lib/api'
import { errorMessage, initials } from './lib/format'
import type { Project, User } from './types'

type View = 'dashboard' | 'projects' | 'templates' | 'tables' | 'ai' | 'preview'

const navigation: { id: View; label: string; icon: LucideIcon }[] = [
  { id: 'dashboard', label: 'Ruang kerja', icon: LayoutDashboard },
  { id: 'projects', label: 'Semua publikasi', icon: Files },
  { id: 'templates', label: 'Template', icon: BookOpenText },
  { id: 'tables', label: 'Data tabel', icon: FileSpreadsheet },
  { id: 'ai', label: 'Studio AI', icon: WandSparkles },
  { id: 'preview', label: 'Pratinjau', icon: Sparkles },
]

const MIN_BOOT_SCREEN_MS = 1200

type WorkspaceProps = {
  user: User
  projects: Project[]
  activeProject: Project | null
  projectError: string
  onLogout: () => void
  onRefreshProjects: (preferredId?: string) => void
  onCreateProject: (input: { title: string; description: string; category: string }) => Promise<Project>
  onDeleteProject: (project: Project) => Promise<void>
}

function Workspace({ user, projects, activeProject, projectError, onLogout, onRefreshProjects, onCreateProject, onDeleteProject }: WorkspaceProps) {
  const [activeView, setActiveView] = useState<View>('dashboard')
  const pageRef = useRef<HTMLElement>(null)
  useGsapEntrance(pageRef, { trigger: activeView })

  const pageLabel = navigation.find((item) => item.id === activeView)?.label ?? 'Ruang kerja'
  const avatar = initials(user.name)

  function openProject(project: Project) {
    onRefreshProjects(project.id)
    setActiveView('templates')
  }

  function requireProjectView() {
    if (!activeProject) {
      return (
        <section className="page-content coming-soon">
          <span className="coming-icon"><WandSparkles size={20} /></span>
          <div className="eyebrow">RUANG PUBLIKASI</div>
          <h1 className="page-title">Belum ada publikasi aktif</h1>
          <p className="page-description">Buat publikasi pertama Anda di Ruang kerja, lalu kembali ke {pageLabel.toLowerCase()}.</p>
          <button className="btn-primary" onClick={() => setActiveView('dashboard')}>Buka ruang kerja <ChevronRight size={15} /></button>
        </section>
      )
    }
    return null
  }

  const missingProjectView = activeView !== 'dashboard' && activeView !== 'projects' ? requireProjectView() : null

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <a className="brand" href="#workspace" onClick={(event) => { event.preventDefault(); setActiveView('dashboard') }}><span className="brand-mark">P.</span><span><span className="brand-name">ruang publikasi</span><span className="brand-subtitle">STUDIO • AI</span></span></a>
        <nav aria-label="Navigasi workspace">
          <div className="nav-label">WORKSPACE</div>
          {navigation.map(({ id, label, icon: Icon }) => <button key={id} className={`nav-link ${activeView === id ? 'active' : ''}`} onClick={() => setActiveView(id)}><span className="nav-icon"><Icon size={15} strokeWidth={1.8} /></span>{label}{id === 'ai' && <span className="nav-new">AI</span>}</button>)}
        </nav>
        <div className="sidebar-project"><span className="sidebar-project-label">PUBLIKASI AKTIF</span><button onClick={() => setActiveView('projects')}><span className="sidebar-project-dot" />{activeProject?.title ?? 'Belum ada publikasi'}<ChevronRight size={13} /></button><small>{activeProject ? `${activeProject.template_count} template · ${activeProject.table_count} tabel` : 'Buat publikasi pertama Anda'}</small></div>
        <div className="sidebar-bottom">
          <button className="help-link"><CircleHelp size={15} /> Pusat bantuan <span>↗</span></button>
          <div className="profile-row"><span className="avatar">{avatar}</span><div className="profile-copy"><div className="profile-name">{user.name}</div><div className="profile-role">{user.email}</div></div><button className="logout-button" onClick={onLogout} aria-label="Keluar"><LogOut size={14} /></button></div>
        </div>
      </aside>

      <div className="main-content">
        <header className="topbar"><div className="breadcrumb">Workspace <span>·</span> <strong>{pageLabel}</strong></div><div className="topbar-actions"><button className="help-mobile" aria-label="Bantuan"><CircleHelp size={15} /></button><button className="icon-button notification-button" aria-label="Notifikasi"><Bell size={14} /><i /></button><button className="topbar-avatar" onClick={onLogout} aria-label="Keluar">{avatar}</button></div></header>
        <main className="page-stage" ref={pageRef}>
          {projectError && <div className="table-notice warning" role="alert">{projectError}</div>}
          {missingProjectView ?? (
            activeView === 'dashboard'
              ? <WorkspacePage user={user} projects={projects} activeProject={activeProject} onOpenProject={openProject} onNavigate={setActiveView} onRefreshProjects={onRefreshProjects} />
              : activeView === 'projects'
                ? <DashboardPage projects={projects} onCreateProject={onCreateProject} onOpenProject={openProject} onDeleteProject={onDeleteProject} />
                : activeView === 'templates' && activeProject
                  ? <TemplateUploader project={activeProject} onChanged={() => onRefreshProjects(activeProject.id)} onNext={() => setActiveView('tables')} />
                  : activeView === 'tables' && activeProject
                    ? <TableEditor project={activeProject} onChanged={() => onRefreshProjects(activeProject.id)} onNext={() => setActiveView('ai')} />
                    : activeView === 'ai' && activeProject
                      ? <AIPanel project={activeProject} onNext={() => setActiveView('preview')} onOpenTables={() => setActiveView('tables')} />
                      : <DocumentPreview project={activeProject!} />
          )}
        </main>
      </div>
    </div>
  )
}

export default function App() {
  const [booting, setBooting] = useState(true)
  const [session, setSession] = useState<User | null>(null)
  const [projects, setProjects] = useState<Project[]>([])
  const [activeProjectId, setActiveProjectId] = useState<string | null>(null)
  const [projectError, setProjectError] = useState('')

  const loadProjects = useCallback(async (preferredId?: string) => {
    setProjectError('')
    try {
      const list = await api.listProjects()
      setProjects(list)
      setActiveProjectId((current) => {
        if (preferredId && list.some((project) => project.id === preferredId)) return preferredId
        if (current && list.some((project) => project.id === current)) return current
        return list[0]?.id ?? null
      })
    } catch (error) {
      setProjectError(errorMessage(error))
    }
  }, [])

  useEffect(() => {
    let alive = true
    let bootTimer: number | undefined
    const bootStartedAt = performance.now()
    ;(async () => {
      try {
        const user = await api.me()
        if (!alive) return
        setSession(user)
        await loadProjects()
      } catch {
        // Anonymous visitor: stay on the login screen.
      } finally {
        const remaining = Math.max(0, MIN_BOOT_SCREEN_MS - (performance.now() - bootStartedAt))
        if (alive && remaining === 0) setBooting(false)
        else if (alive) bootTimer = window.setTimeout(() => setBooting(false), remaining)
      }
    })()
    return () => {
      alive = false
      if (bootTimer !== undefined) window.clearTimeout(bootTimer)
    }
  }, [loadProjects])

  async function handleLogout() {
    try {
      await api.logout()
    } catch {
      // Session might already be gone; clear local state regardless.
    }
    setSession(null)
    setProjects([])
    setActiveProjectId(null)
  }

  async function handleDeleteProject(project: Project) {
    await api.deleteProject(project.id)
    const remaining = projects.filter((item) => item.id !== project.id)
    setProjects(remaining)
    if (activeProjectId === project.id) {
      setActiveProjectId(remaining[0]?.id ?? null)
    }
  }

  async function handleCreateProject(input: { title: string; description: string; category: string }) {
    const project = await api.createProject(input)
    setProjects((current) => [project, ...current])
    setActiveProjectId(project.id)
    return project
  }

  if (booting) {
    return (
      <main className="boot-screen" role="status" aria-live="polite" aria-label="Menyiapkan ruang kerja">
        <div className="boot-scene" aria-hidden="true">
          <span className="boot-light boot-light-one" />
          <span className="boot-light boot-light-two" />
          <span className="boot-orbit boot-orbit-one"><i /></span>
          <span className="boot-orbit boot-orbit-two"><i /></span>
          <span className="boot-sweep" />
        </div>
        <div className="boot-brand"><span className="boot-brand-mark">P.</span><span>RUANG PUBLIKASI<small>STUDIO • AI</small></span></div>
        <section className="boot-content">
          <div className="boot-core" aria-hidden="true"><span className="boot-core-ring" /><span className="boot-core-glow"><Sparkles size={25} strokeWidth={1.4} /></span></div>
          <p className="boot-eyebrow">MENYIAPKAN WORKSPACE</p>
          <h1>Ruang ide Anda<br /><em>segera terbuka.</em></h1>
          <p className="boot-copy">Menghubungkan sesi dan publikasi Anda.</p>
          <div className="boot-progress" aria-hidden="true"><span /></div>
          <div className="boot-status"><i /> MENGHUBUNGKAN KE SERVER</div>
        </section>
        <div className="boot-tagline" aria-hidden="true">DARI IDE MENJADI CERITA YANG BERARTI</div>
      </main>
    )
  }

  if (!session) {
    return <LoginPage onAuthenticated={(user) => { setSession(user); void loadProjects() }} />
  }

  const activeProject = projects.find((project) => project.id === activeProjectId) ?? projects[0] ?? null

  return (
    <Workspace
      user={session}
      projects={projects}
      activeProject={activeProject}
      projectError={projectError}
      onLogout={() => void handleLogout()}
      onRefreshProjects={(preferredId) => void loadProjects(preferredId)}
      onCreateProject={handleCreateProject}
      onDeleteProject={handleDeleteProject}
    />
  )
}
