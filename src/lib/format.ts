import type { Project, Tone } from '../types'

export function toneForCategory(category: string): Tone {
  const key = category.toLowerCase()
  if (key.includes('buletin')) return 'sage'
  if (key.includes('riset') || key.includes('jurnal')) return 'gold'
  if (key.includes('instansi') || key.includes('data')) return 'blue'
  if (key.includes('lain')) return 'blue'
  return 'terracotta'
}

export function progressForProject(project: Project): number {
  const score = 8 + project.template_count * 16 + project.table_count * 14 + project.asset_count * 8
  return Math.max(5, Math.min(96, score))
}

export function relativeTime(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return 'Baru saja'
  const diff = Date.now() - date.getTime()
  const minute = 60_000
  const hour = 60 * minute
  const day = 24 * hour
  if (diff < minute) return 'Baru saja'
  if (diff < hour) return `${Math.max(1, Math.round(diff / minute))} menit lalu`
  if (diff < day) return `${Math.round(diff / hour)} jam lalu`
  if (diff < 7 * day) return `${Math.round(diff / day)} hari lalu`
  return date.toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' })
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

export function initials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? '')
    .join('') || 'U'
}

export function yearOf(iso: string): string {
  const date = new Date(iso)
  return Number.isNaN(date.getTime()) ? String(new Date().getFullYear()) : String(date.getFullYear())
}

export function errorMessage(error: unknown): string {
  if (error instanceof Error && error.message) return error.message
  return 'Terjadi kesalahan. Silakan coba lagi.'
}
