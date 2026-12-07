import { ArrowRight, Check, Sparkles } from 'lucide-react'
import ChapterStudio from './ChapterStudio'
import type { Project } from '../types'

type AIPanelProps = {
  project: Project
  onNext: () => void
  onOpenTables?: () => void
}

export default function AIPanel({ project, onNext, onOpenTables }: AIPanelProps) {
  return (
    <section className="page-content ai-page">
      <div className="ai-page-heading" data-animate>
        <div>
          <div className="eyebrow">RUANG KERJA <span>·</span> {project.title}</div>
          <h1 className="page-title">Studio <em>per bab.</em></h1>
          <p className="page-description">Klik teks di pratinjau untuk mengedit. Ganti gambar bab, buat grafik dari tabel, lalu lihat hasilnya langsung di template.</p>
        </div>
        <div className="ai-model-chip"><span><Sparkles size={12} /></span><div><strong>Editor template</strong><small>Per bab · tanpa menu tambahan</small></div><i /></div>
      </div>

      <ChapterStudio project={project} onOpenTables={onOpenTables} />

      <div className="table-page-next"><span><Check size={12} /> Teks, gambar, dan grafik masuk ke pratinjau bab</span><button className="btn-primary" onClick={onNext}>Lanjut ke pratinjau <ArrowRight size={14} /></button></div>
    </section>
  )
}
