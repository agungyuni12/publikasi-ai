import { useLayoutEffect, useRef, useState, type MouseEvent } from 'react'
import { Archive, ArrowDownToLine, ChevronRight, FileImage, FileText, Gauge, LoaderCircle, ShieldCheck, Sparkles, X } from 'lucide-react'
import { animateModalIn } from '../utils/animations'

export type ExportFormat = 'pdf' | 'docx' | 'zip'
export type ExportQuality = 'high' | 'draft'
export type ExportOptions = { format: ExportFormat; quality: ExportQuality }

type ExportModalProps = {
  open: boolean
  onClose: () => void
  onConfirm: (options: ExportOptions) => Promise<void> | void
  projectTitle?: string
}

const formats: { id: ExportFormat; name: string; extension: string; description: string; icon: typeof FileText; detail: string }[] = [
  { id: 'pdf', name: 'PDF', extension: '.pdf', description: 'Siap dibagikan & dicetak', icon: FileText, detail: 'Tata letak tetap' },
  { id: 'docx', name: 'Word', extension: '.docx', description: 'Lanjutkan edit di Word', icon: FileText, detail: 'Teks dapat disunting' },
  { id: 'zip', name: 'Paket ZIP', extension: '.zip', description: 'Dokumen + aset sumber', icon: Archive, detail: 'Semua aset terkait' },
]

export default function ExportModal({ open, onClose, onConfirm, projectTitle = 'Publikasi' }: ExportModalProps) {
  const [format, setFormat] = useState<ExportFormat>('pdf')
  const [quality, setQuality] = useState<ExportQuality>('high')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')
  const modalRef = useRef<HTMLElement>(null)

  useLayoutEffect(() => {
    if (open) animateModalIn(modalRef.current)
  }, [open])

  if (!open) return null

  function closeOnBackdrop(event: MouseEvent<HTMLDivElement>) {
    if (event.currentTarget === event.target && !submitting) onClose()
  }

  async function confirmExport() {
    setSubmitting(true)
    setError('')
    try {
      await onConfirm({ format, quality })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ekspor gagal. Silakan coba lagi.')
    } finally {
      setSubmitting(false)
    }
  }

  const selectedFormat = formats.find((item) => item.id === format) ?? formats[0]
  const fileName = `${projectTitle.replace(/\s+/g, '_')}${selectedFormat.extension}`

  return (
    <div className="modal-backdrop export-backdrop" onMouseDown={closeOnBackdrop}>
      <section ref={modalRef} className="modal-card export-modal" role="dialog" aria-modal="true" aria-labelledby="export-modal-title">
        <div className="modal-header export-modal-header"><div><span className="eyebrow">LANGKAH TERAKHIR</span><h2 className="modal-title" id="export-modal-title">Simpan cerita Anda.</h2><p className="modal-copy">Pilih format yang paling cocok untuk tujuan publikasi.</p></div><button className="modal-close" onClick={onClose} aria-label="Tutup" disabled={submitting}><X size={16} /></button></div>
        <div className="modal-body export-modal-body">
          <div className="export-section-label"><span>FORMAT PUBLIKASI</span><span>Dibuat oleh server</span></div>
          <div className="export-format-grid">{formats.map((item) => { const Icon = item.icon; return <button type="button" className={`export-format-card ${format === item.id ? 'active' : ''}`} onClick={() => setFormat(item.id)} key={item.id} disabled={submitting}><span className={`export-format-icon format-${item.id}`}><Icon size={18} /></span><span className="export-format-copy"><strong>{item.name}</strong><small>{item.description}</small><i>{item.detail}</i></span><span className="export-radio">{format === item.id && <i />}</span></button> })}</div>

          <div className="export-section-label quality-label"><span>KUALITAS DOKUMEN</span><span><Gauge size={12} /> Pilih kebutuhan</span></div>
          <div className="export-quality-options"><button className={quality === 'high' ? 'active' : ''} onClick={() => setQuality('high')} disabled={submitting}><span className="quality-badge quality-print"><FileImage size={13} /></span><span><strong>Kualitas tinggi</strong><small>300 DPI · Ideal untuk cetak</small></span><span className="export-radio">{quality === 'high' && <i />}</span></button><button className={quality === 'draft' ? 'active' : ''} onClick={() => setQuality('draft')} disabled={submitting}><span className="quality-badge quality-draft"><Sparkles size={13} /></span><span><strong>Draft ringan</strong><small>96 DPI · Cepat dibagikan</small></span><span className="export-radio">{quality === 'draft' && <i />}</span></button></div>

          <div className="export-file-summary"><span className="export-summary-icon"><selectedFormat.icon size={16} /></span><div><strong>{fileName}</strong><small><ShieldCheck size={11} /> Disusun dari data & aset di server</small></div><div className="export-summary-size"><span>Format</span><strong>{selectedFormat.name}</strong></div></div>
          <div className="export-demo-note"><span><ShieldCheck size={12} /></span><p><strong>Ekspor dijalankan di server.</strong> Server menggabungkan template, tabel, ulasan, dan grafik menjadi berkas final lalu mengirimkan tautan unduhan.</p></div>
          {error && <div className="auth-notice" role="alert">{error}</div>}
          <div className="export-modal-footer"><button className="btn-secondary" onClick={onClose} disabled={submitting}>Kembali ke pratinjau</button><button className="btn-primary" onClick={() => void confirmExport()} disabled={submitting}>{submitting ? <><LoaderCircle size={14} className="spin" /> Menyiapkan…</> : <><ArrowDownToLine size={14} /> Siapkan {selectedFormat.name} <ChevronRight size={13} /></>}</button></div>
        </div>
      </section>
    </div>
  )
}
