import { useState } from 'react'
import type { Project, Tone } from '../types'
import { toneForCategory, yearOf } from '../lib/format'

const illustrations: Record<Tone, { background: string; mark: string }> = {
  terracotta: { background: 'linear-gradient(145deg,#edbd98,#d07d59)', mark: 'Tumbuh\nbersama' },
  sage: { background: 'linear-gradient(145deg,#c7c9a9,#75836e)', mark: 'Cerita\ndaerah' },
  gold: { background: 'linear-gradient(145deg,#eacb8d,#b77d4e)', mark: 'Pangan\nberkelanjutan' },
  blue: { background: 'linear-gradient(145deg,#b6c8c0,#718a83)', mark: 'Data untuk\nkehidupan' },
}

export default function ProjectCover({ project, index, coverUrl }: { project: Project; index: number; coverUrl?: string }) {
  const [coverFailed, setCoverFailed] = useState(false)
  const tone = toneForCategory(project.category)
  const cover = illustrations[tone]

  return (
    <div className={`project-cover cover-${tone}`} style={{ background: cover.background }}>
      <div className="cover-orb" />
      <div className="cover-topline"><span>{project.category.toUpperCase()}</span><span>{yearOf(project.created_at)}</span></div>
      <span className="cover-index">0{index + 1}</span>
      <div className="cover-illustration"><i /><i /><i /><b /></div>
      <div className="cover-copy"><span className="cover-minimark">RUANG PUBLIKASI</span><strong>{cover.mark.split('\n').map((line) => <span key={line}>{line}</span>)}</strong></div>
      <div className="cover-footer"><span>{project.title.slice(0, 18).toUpperCase()}</span><span>EDISI 01</span></div>
      {coverUrl && !coverFailed ? <img className="project-cover-image" src={coverUrl} alt={`Sampul ${project.title}`} loading="lazy" onError={() => setCoverFailed(true)} /> : null}
    </div>
  )
}
