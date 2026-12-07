import { useEffect, useMemo, useRef, useState } from 'react'
import { AlertCircle, ArrowRight, BookOpenText, Check, ChevronLeft, ChevronRight, FilePlus2, FileSpreadsheet, ImagePlus, LoaderCircle, RefreshCw, Search, Sparkles, Trash2, X } from 'lucide-react'
import { api } from '../lib/api'
import { errorMessage } from '../lib/format'
import ImagePlacementCanvas from './ImagePlacementCanvas'
import OnPagePlacement from './OnPagePlacement'
import type { ExtraPage, Project, StudioBab, StudioBlock, StudioChapter, StudioImageSlot } from '../types'

const BLOCK_PAGE_SIZE = 8

function isPreviewImage(url: string): boolean {
  const path = url.split('?')[0].toLowerCase()
  return ['.png', '.jpg', '.jpeg', '.webp', '.gif', '.svg'].some((extension) => path.endsWith(extension))
}

type ChapterStudioProps = {
  project: Project
  onOpenTables?: () => void
}

export default function ChapterStudio({ project, onOpenTables }: ChapterStudioProps) {
  const [babs, setBabs] = useState<StudioBab[]>([])
  const [loadingBabs, setLoadingBabs] = useState(true)
  const [babsError, setBabsError] = useState('')
  const [selectedId, setSelectedId] = useState<string | null>(null)

  const [chapter, setChapter] = useState<StudioChapter | null>(null)
  const [loadingChapter, setLoadingChapter] = useState(false)
  const [chapterError, setChapterError] = useState('')

  const [blockQuery, setBlockQuery] = useState('')
  const [blockPage, setBlockPage] = useState(0)
  const [selectedBlockKey, setSelectedBlockKey] = useState<string | null>(null)
  const [editText, setEditText] = useState('')
  const [saving, setSaving] = useState(false)
  const [generating, setGenerating] = useState(false)
  const [refreshing, setRefreshing] = useState(false)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')
  const [previewKey, setPreviewKey] = useState(0)
  const [chartTableId, setChartTableId] = useState('')
  const [chartType, setChartType] = useState<'bar' | 'line' | 'pie'>('bar')
  const [chartX, setChartX] = useState('')
  const [chartY, setChartY] = useState('')
  const [chartSvg, setChartSvg] = useState('')
  const [chartLoading, setChartLoading] = useState(false)
  const [chartAssetId, setChartAssetId] = useState('')
  const [chartSlotKey, setChartSlotKey] = useState('')
  const [imageSlot, setImageSlot] = useState<StudioImageSlot | null>(null)
  const [imageFile, setImageFile] = useState<File | null>(null)
  const [imagePrompt, setImagePrompt] = useState('')
  const [imageKind, setImageKind] = useState<'cover' | 'divider'>('cover')
  const [imageBusy, setImageBusy] = useState(false)
  const [placementSlot, setPlacementSlot] = useState<StudioImageSlot | null>(null)
  const [extraFormOpen, setExtraFormOpen] = useState(false)
  const [editingExtraId, setEditingExtraId] = useState<string | null>(null)
  const [extraTitle, setExtraTitle] = useState('')
  const [extraSide, setExtraSide] = useState<'left' | 'right'>('right')
  const [extraContent, setExtraContent] = useState('')
  const [extraAfterPage, setExtraAfterPage] = useState(-1)
  const [extraBusy, setExtraBusy] = useState(false)
  const [splitOpen, setSplitOpen] = useState(false)
  const [splitBefore, setSplitBefore] = useState('')
  const [splitAfter, setSplitAfter] = useState('')
  const [splitPage, setSplitPage] = useState(0)
  const [splitSide, setSplitSide] = useState<'left' | 'right'>('right')
  const [splitBusy, setSplitBusy] = useState(false)
  const [pageBusy, setPageBusy] = useState(false)
  const editTextareaRef = useRef<HTMLTextAreaElement>(null)
  const [imageScale, setImageScale] = useState(1)
  const [imageOffsetX, setImageOffsetX] = useState(0)
  const [imageOffsetY, setImageOffsetY] = useState(0)

  useEffect(() => {
    let alive = true
    setLoadingBabs(true)
    setBabsError('')
    setBabs([])
    setSelectedId(null)
    setChapter(null)
    api.studioBabs(project.id)
      .then((list) => {
        if (!alive) return
        setBabs(list)
        if (list.length) setSelectedId(list[0].template_id)
      })
      .catch((err) => { if (alive) setBabsError(errorMessage(err)) })
      .finally(() => { if (alive) setLoadingBabs(false) })
    return () => { alive = false }
  }, [project.id])

  useEffect(() => {
    if (!selectedId) return
    let alive = true
    setLoadingChapter(true)
    setChapterError('')
    setChapter(null)
    setBlockQuery('')
    setBlockPage(0)
    setSelectedBlockKey(null)
    setEditText('')
    setNotice('')
    setError('')
    api.studioChapter(project.id, selectedId)
      .then((data) => {
        if (!alive) return
        setChapter(data)
        const first = data.blocks[0]
        if (first) {
          setSelectedBlockKey(first.block_key)
          setEditText(first.text)
        }
        const firstTable = data.tables[0]
        setChartTableId(firstTable?.table_id ?? '')
        setChartX(firstTable?.columns[0] ?? '')
        setChartY(firstTable?.columns[1] ?? firstTable?.columns[0] ?? '')
        setChartSvg('')
        setChartAssetId('')
        const firstSlot = (data.images ?? []).find((image) => (image.kind ?? '').toUpperCase() === 'PDF') ?? (data.images ?? [])[0]
        setChartSlotKey(firstSlot?.image_key ?? '')
      })
      .catch((err) => { if (alive) setChapterError(errorMessage(err)) })
      .finally(() => { if (alive) setLoadingChapter(false) })
    return () => { alive = false }
  }, [project.id, selectedId])

  useEffect(() => {
    const table = chapter?.tables.find((item) => item.table_id === chartTableId) ?? chapter?.tables[0]
    if (!table) {
      setChartX('')
      setChartY('')
      return
    }
    setChartX((current) => table.columns.includes(current) ? current : (table.columns[0] ?? ''))
    setChartY((current) => table.columns.includes(current) && current !== chartX ? current : (table.columns[1] ?? table.columns[0] ?? ''))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [chartTableId, chapter?.tables])

  const blocks = chapter?.blocks ?? []
  const selectedBlock = blocks.find((block) => block.block_key === selectedBlockKey) ?? null
  const filteredBlocks = useMemo(() => {
    const query = blockQuery.trim().toLowerCase()
    if (!query) return blocks
    return blocks.filter((block) => block.text.toLowerCase().includes(query) || block.original_text.toLowerCase().includes(query))
  }, [blocks, blockQuery])
  const blockPageCount = Math.max(1, Math.ceil(filteredBlocks.length / BLOCK_PAGE_SIZE))
  const safeBlockPage = Math.min(blockPage, blockPageCount - 1)
  const visibleBlocks = filteredBlocks.slice(safeBlockPage * BLOCK_PAGE_SIZE, (safeBlockPage + 1) * BLOCK_PAGE_SIZE)
  const blockStart = filteredBlocks.length ? safeBlockPage * BLOCK_PAGE_SIZE + 1 : 0
  const blockEnd = Math.min((safeBlockPage + 1) * BLOCK_PAGE_SIZE, filteredBlocks.length)

  const selectedBab = babs.find((bab) => bab.template_id === selectedId)
  const babName = (selectedBab?.file_name ?? chapter?.template.file_name ?? '').replace(/\.(indd|idml|docx|zip)$/i, '')
  const preview = chapter?.preview
  const layout = chapter?.layout
  const chartTable = chapter?.tables.find((table) => table.table_id === chartTableId)
  const chartColumns = chartTable?.columns ?? []
  const images = chapter?.images ?? []
  const extraPages = chapter?.extra_pages ?? []
  const pageManager = chapter?.page_manager
  const deletedPageSet = new Set(pageManager?.deleted_pages ?? [])
  const duplicateCount = (page: number) => (pageManager?.duplicates ?? []).filter((item) => item.source_page === page).length

  function chooseBlock(block: StudioBlock) {
    setSelectedBlockKey(block.block_key)
    setEditText(block.text)
    setNotice('')
    setError('')
    const index = blocks.findIndex((item) => item.block_key === block.block_key)
    if (index >= 0) {
      setBlockQuery('')
      setBlockPage(Math.floor(index / BLOCK_PAGE_SIZE))
    }
  }

  async function refreshPreview(force = false) {
    if (!chapter) return
    setRefreshing(true)
    try {
      const result = await api.studioChapterLayout(project.id, chapter.template.template_id, force)
      setChapter((current) => current ? { ...current, preview: result.preview, layout: result.layout } : current)
      setPreviewKey((current) => current + 1)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setRefreshing(false)
    }
  }

  function openImage(slot: StudioImageSlot) {
    setImageSlot(slot)
    setImageFile(null)
    setImagePrompt(`Ilustrasi editorial untuk ${(slot.name || 'cover').replace(/\.[^.]+$/, '')}`)
    setImageKind('cover')
    setImageScale(slot.scale && slot.scale > 0 ? slot.scale : 1)
    setImageOffsetX(slot.offset_x ?? 0)
    setImageOffsetY(slot.offset_y ?? 0)
    setNotice('')
    setError('')
  }

  async function uploadImage() {
    if (!chapter || !imageSlot || !imageFile) return
    setImageBusy(true)
    setError('')
    setNotice('')
    try {
      const result = await api.uploadStudioImage(project.id, chapter.template.template_id, imageSlot.image_key, imageFile, { scale: imageScale, offset_x: imageOffsetX, offset_y: imageOffsetY })
      const key = imageSlot.image_key
      setChapter((current) => current ? { ...current, images: (current.images ?? []).map((item) => item.image_key === key ? { ...item, overridden: true, source: 'upload', has_source: true, source_url: result.source_url, scale: imageScale, offset_x: imageOffsetX, offset_y: imageOffsetY } : item) } : current)
      setImageSlot(null)
      setImageFile(null)
      setNotice('Gambar diganti. Pratinjau diperbarui.')
      await refreshPreview(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setImageBusy(false)
    }
  }

  async function generateImage() {
    if (!chapter || !imageSlot || !imagePrompt.trim()) return
    setImageBusy(true)
    setError('')
    setNotice('')
    try {
      const asset = await api.generateImage(project.id, { prompt: imagePrompt.trim(), type: imageKind, aspect_ratio: '4:5' })
      const result = await api.setStudioImageAsset(project.id, chapter.template.template_id, imageSlot.image_key, asset.asset_id, { scale: imageScale, offset_x: imageOffsetX, offset_y: imageOffsetY })
      const key = imageSlot.image_key
      setChapter((current) => current ? { ...current, images: (current.images ?? []).map((item) => item.image_key === key ? { ...item, overridden: true, source: 'ai', has_source: true, source_url: result.source_url, scale: imageScale, offset_x: imageOffsetX, offset_y: imageOffsetY } : item) } : current)
      setImageSlot(null)
      setNotice('Gambar AI dipasang. Pratinjau diperbarui.')
      await refreshPreview(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setImageBusy(false)
    }
  }

  async function saveImageTransform() {
    if (!chapter || !imageSlot) return
    setImageBusy(true)
    setError('')
    setNotice('')
    try {
      await api.updateStudioImageTransform(project.id, chapter.template.template_id, imageSlot.image_key, { scale: imageScale, offset_x: imageOffsetX, offset_y: imageOffsetY })
      const key = imageSlot.image_key
      setChapter((current) => current ? { ...current, images: (current.images ?? []).map((item) => item.image_key === key ? { ...item, scale: imageScale, offset_x: imageOffsetX, offset_y: imageOffsetY } : item) } : current)
      setImageSlot(null)
      setNotice('Posisi gambar diperbarui. Pratinjau dirender ulang.')
      await refreshPreview(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setImageBusy(false)
    }
  }

  async function saveOnPage() {
    if (!chapter || !placementSlot) return
    setImageBusy(true)
    setError('')
    setNotice('')
    try {
      await api.updateStudioImageTransform(project.id, chapter.template.template_id, placementSlot.image_key, { scale: imageScale, offset_x: imageOffsetX, offset_y: imageOffsetY })
      const key = placementSlot.image_key
      setChapter((current) => current ? { ...current, images: (current.images ?? []).map((item) => item.image_key === key ? { ...item, scale: imageScale, offset_x: imageOffsetX, offset_y: imageOffsetY } : item) } : current)
      setPlacementSlot(null)
      setNotice('Posisi gambar diperbarui dari halaman.')
      await refreshPreview(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setImageBusy(false)
    }
  }

  async function resetImage() {
    if (!chapter || !imageSlot) return
    setImageBusy(true)
    setError('')
    setNotice('')
    try {
      await api.resetStudioImage(project.id, chapter.template.template_id, imageSlot.image_key)
      const key = imageSlot.image_key
      setChapter((current) => current ? { ...current, images: (current.images ?? []).map((item) => item.image_key === key ? { ...item, overridden: false, source: undefined, has_source: false, source_url: undefined } : item) } : current)
      setImageSlot(null)
      setNotice('Gambar dikembalikan ke template.')
      await refreshPreview(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setImageBusy(false)
    }
  }

  function openNewExtraPage() {
    const line = layout?.lines.find((item) => item.block_key === selectedBlockKey)
    const page = line?.page ?? Math.max(0, (layout?.pages.length ?? 1) - 1)
    setEditingExtraId(null)
    setExtraTitle('Lanjutan')
    setExtraSide(page % 2 === 0 ? 'right' : 'left')
    setExtraContent('')
    setExtraAfterPage(page)
    setExtraFormOpen(true)
  }

  function openEditExtraPage(extra: ExtraPage) {
    setEditingExtraId(extra.extra_id)
    setExtraTitle(extra.title || 'Lanjutan')
    setExtraSide(extra.side === 'left' ? 'left' : 'right')
    setExtraContent(extra.content || '')
    setExtraAfterPage(extra.after_page ?? -1)
    setExtraFormOpen(true)
  }

  async function saveExtraPage() {
    if (!chapter) return
    setExtraBusy(true)
    setError('')
    setNotice('')
    try {
      const payload = { title: extraTitle.trim() || 'Lanjutan', side: extraSide, content: extraContent, after_page: extraAfterPage }
      const saved = editingExtraId
        ? await api.updateExtraPage(project.id, chapter.template.template_id, editingExtraId, payload)
        : await api.createExtraPage(project.id, chapter.template.template_id, payload)
      setChapter((current) => {
        if (!current) return current
        const list = current.extra_pages ?? []
        const next = editingExtraId ? list.map((item) => item.extra_id === editingExtraId ? saved : item) : [...list, saved]
        return { ...current, extra_pages: next }
      })
      setExtraFormOpen(false)
      setEditingExtraId(null)
      setNotice(editingExtraId ? 'Halaman tambahan diperbarui.' : 'Halaman tambahan dibuat.')
      await refreshPreview(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setExtraBusy(false)
    }
  }

  async function deleteExtraPage(extra: ExtraPage) {
    if (!chapter) return
    if (!window.confirm('Hapus halaman tambahan ini?')) return
    setExtraBusy(true)
    setError('')
    try {
      await api.deleteExtraPage(project.id, chapter.template.template_id, extra.extra_id)
      setChapter((current) => current ? { ...current, extra_pages: (current.extra_pages ?? []).filter((item) => item.extra_id !== extra.extra_id) } : current)
      if (editingExtraId === extra.extra_id) setExtraFormOpen(false)
      setNotice('Halaman tambahan dihapus.')
      await refreshPreview(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setExtraBusy(false)
    }
  }

  function openSplitDialog() {
    if (!selectedBlock) return
    const text = editText
    const textarea = editTextareaRef.current
    let position = textarea?.selectionStart ?? Math.floor(text.length * 0.6)
    if (position <= 0 || position >= text.length) {
      const candidates = [text.lastIndexOf('\n\n'), text.lastIndexOf('. '), text.lastIndexOf('\n')]
      position = Math.max(...candidates.filter((index) => index > 0 && index < text.length - 1))
      if (position <= 0) position = Math.floor(text.length * 0.6)
    }
    position = Math.max(1, Math.min(text.length - 1, position))
    const line = layout?.lines.find((item) => item.block_key === selectedBlock.block_key)
    const page = line?.page ?? Math.max(0, (layout?.pages.length ?? 1) - 1)
    setSplitBefore(text.slice(0, position))
    setSplitAfter(text.slice(position))
    setSplitPage(page)
    setSplitSide(page % 2 === 0 ? 'right' : 'left')
    setSplitOpen(true)
    setError('')
    setNotice('')
  }

  async function confirmSplit() {
    if (!chapter || !selectedBlock) return
    if (!splitBefore.trim() || !splitAfter.trim()) {
      setError('Bagian “tetap di halaman ini” dan “pindah ke halaman baru” harus sama-sama berisi teks.')
      return
    }
    setSplitBusy(true)
    setError('')
    setNotice('')
    try {
      await api.saveStudioBlock(project.id, chapter.template.template_id, selectedBlock.block_key, splitBefore)
      await api.createExtraPage(project.id, chapter.template.template_id, {
        title: `Lanjutan · ${selectedBlock.original_text.slice(0, 32)}`,
        side: splitSide,
        content: splitAfter,
        after_page: splitPage,
      })
      const refreshed = await api.studioChapter(project.id, chapter.template.template_id)
      setChapter(refreshed)
      const stillThere = refreshed.blocks.find((block) => block.block_key === selectedBlock.block_key)
      if (stillThere) {
        setSelectedBlockKey(stillThere.block_key)
        setEditText(stillThere.text)
      }
      setSplitOpen(false)
      setNotice(`Sisa teks dipindah ke halaman baru setelah halaman ${splitPage + 1} (${splitSide === 'left' ? 'kiri' : 'kanan'}).`)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSplitBusy(false)
    }
  }

  async function runPageAction(action: () => Promise<unknown>, message: string) {
    if (!chapter) return
    setPageBusy(true)
    setError('')
    setNotice('')
    try {
      await action()
      const refreshed = await api.studioChapter(project.id, chapter.template.template_id)
      setChapter(refreshed)
      setNotice(message)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setPageBusy(false)
    }
  }

  async function generateChart() {
    if (!chapter || !chartTableId || !chartX || !chartY) {
      setError('Pilih tabel, tipe grafik, dan kolom terlebih dahulu.')
      return
    }
    setChartLoading(true)
    setError('')
    setNotice('')
    try {
      const result = await api.createChart(project.id, { table_id: chartTableId, chart_type: chartType, x_column: chartX, y_column: chartY })
      setChartSvg(result.svg_content)
      setChartAssetId(result.chart_id)
      setNotice('Grafik dibuat langsung dari data tabel (tanpa AI).')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setChartLoading(false)
    }
  }

  async function installChart() {
    if (!chapter || !chartAssetId || !chartSlotKey) return
    setImageBusy(true)
    setError('')
    setNotice('')
    try {
      const result = await api.setStudioImageAsset(project.id, chapter.template.template_id, chartSlotKey, chartAssetId)
      setChapter((current) => current ? { ...current, images: (current.images ?? []).map((item) => item.image_key === chartSlotKey ? { ...item, overridden: true, source: 'chart', has_source: true, source_url: result.source_url } : item) } : current)
      setNotice('Grafik dipasang ke slot template. Pratinjau diperbarui.')
      await refreshPreview(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setImageBusy(false)
    }
  }

  async function saveBlock() {
    if (!chapter || !selectedBlock) return
    setSaving(true)
    setError('')
    setNotice('')
    try {
      const result = await api.saveStudioBlock(project.id, chapter.template.template_id, selectedBlock.block_key, editText, true)
      if (result.paginated) {
        const refreshed = await api.studioChapter(project.id, chapter.template.template_id)
        setChapter(refreshed)
        const stillThere = refreshed.blocks.find((block) => block.block_key === selectedBlock.block_key)
        if (stillThere) {
          setSelectedBlockKey(stillThere.block_key)
          setEditText(stillThere.text)
        }
        setNotice(`Teks disimpan. Sisa teks otomatis dipindah ke ${result.extra_pages ?? 1} halaman tambahan.`)
      } else {
        setChapter((current) => current ? {
          ...current,
          blocks: current.blocks.map((block) => block.block_key === selectedBlock.block_key ? { ...block, text: result.text, edited: result.edited } : block),
        } : current)
        setEditText(result.text)
        setNotice(result.edited ? 'Teks blok disimpan. Pratinjau bab dirender ulang.' : 'Blok dikembalikan ke teks template.')
        await refreshPreview(true)
      }
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function resetBlock() {
    if (!chapter || !selectedBlock) return
    setSaving(true)
    setError('')
    setNotice('')
    try {
      await api.resetStudioBlock(project.id, chapter.template.template_id, selectedBlock.block_key)
      setChapter((current) => current ? {
        ...current,
        blocks: current.blocks.map((block) => block.block_key === selectedBlock.block_key ? { ...block, text: block.original_text, edited: false } : block),
      } : current)
      setEditText(selectedBlock.original_text)
      setNotice('Blok direset ke teks asli template.')
      await refreshPreview(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function generateBlock() {
    if (!chapter || !selectedBlock) return
    setGenerating(true)
    setError('')
    setNotice('')
    try {
      const result = await api.generateStudioBlock(
        project.id,
        chapter.template.template_id,
        selectedBlock.block_key,
        'Tulis ulang paragraf ini agar lebih mengalir, formal, dan tetap sesuai data pada bab.',
      )
      setEditText(result.text)
      setNotice(result.source === 'remote' ? 'Teks AI dibuat. Periksa lalu klik Simpan.' : 'Draf teks dibuat dari data tabel. Periksa lalu klik Simpan.')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setGenerating(false)
    }
  }

  if (loadingBabs) {
    return <div className="empty-state"><LoaderCircle size={16} className="spin" /> Memuat daftar bab…</div>
  }
  if (babsError) {
    return <div className="table-notice warning" role="alert"><AlertCircle size={14} /> {babsError}</div>
  }
  if (!babs.length) {
    return <div className="empty-state">Belum ada template. Unggah template terlebih dahulu untuk mulai menyunting per bab.</div>
  }

  return (
    <div className="chapter-studio">
      <aside className="chapter-bab-list card">
        <div className="chapter-panel-head"><div><span className="eyebrow">DAFTAR BAB</span><strong>{babs.length} file template</strong></div><BookOpenText size={15} /></div>
        <div className="chapter-bab-scroll">
          {babs.map((bab, index) => (
            <button key={bab.template_id} className={`chapter-bab-item ${bab.template_id === selectedId ? 'active' : ''}`} onClick={() => setSelectedId(bab.template_id)}>
              <span className="chapter-bab-number">{String(index + 1).padStart(2, '0')}</span>
              <span className="chapter-bab-copy"><strong>{bab.file_name.replace(/\.(indd|idml|docx|zip)$/i, '')}</strong><small>{bab.table_count} tabel</small></span>
              <ChevronRight size={13} />
            </button>
          ))}
        </div>
      </aside>

      <div className="chapter-preview card">
        <div className="chapter-preview-head">
          <div><span className="eyebrow">PRATINJAU BAB</span><strong>{babName || 'Pilih bab'}</strong></div>
          <div className="chapter-preview-actions">
            <button className="btn-secondary" onClick={() => void refreshPreview(true)} disabled={refreshing || !chapter}><RefreshCw size={13} className={refreshing ? 'spin' : ''} /> Segarkan</button>
            {preview?.pdf_url && <a className="btn-quiet" href={preview.pdf_url} target="_blank" rel="noreferrer">Buka <ArrowRight size={12} /></a>}
          </div>
        </div>

        {preview?.warnings && preview.warnings.length > 0 && (
          <div className="chapter-warnings" role="status"><AlertCircle size={13} /><div>{preview.warnings.map((warning) => <span key={warning}>{warning}</span>)}</div></div>
        )}

        {layout?.pages.length ? <div className="chapter-preview-hint">Klik teks paragraf untuk mengedit. Untuk gambar/grafik: panel Gambar & Grafik → Ganti → Atur langsung di halaman. Teks tabel diatur lewat Data tabel.</div> : null}

        {loadingChapter ? (
          <div className="empty-state"><LoaderCircle size={16} className="spin" /> Menyiapkan pratinjau dan blok teks…</div>
        ) : chapterError ? (
          <div className="table-notice warning" role="alert"><AlertCircle size={14} /> {chapterError}</div>
        ) : layout?.pages.length ? (
          <div className="chapter-pages">
            {layout.pages.map((page) => (
              <div className="chapter-page" key={page.index} id={`chapter-page-${page.index}`}>
                <img src={`${page.image_url}?v=${previewKey}`} alt={`Halaman ${page.index + 1}`} loading="lazy" />
                {layout.lines.filter((line) => line.page === page.index && line.w > 0 && line.h > 0).map((line, index) => {
                  const block = blocks.find((item) => item.block_key === line.block_key)
                  if (!block) return null
                  return <button key={`${line.block_key}-${index}`} className={`chapter-hotspot ${selectedBlockKey === line.block_key ? 'active' : ''}`} style={{ left: `${line.x * 100}%`, top: `${line.y * 100}%`, width: `${line.w * 100}%`, height: `${line.h * 100}%` }} onClick={() => chooseBlock(block)} title={`Edit: ${line.text}`} aria-label={`Edit ${line.text}`} />
                })}
                {placementSlot && placementSlot.page === page.index && placementSlot.kind === 'PDF' && placementSlot.source_url && placementSlot.width && placementSlot.height ? (
                  <OnPagePlacement
                    sourceUrl={placementSlot.source_url}
                    frameWidth={placementSlot.width}
                    frameHeight={placementSlot.height}
                    scale={imageScale}
                    offsetX={imageOffsetX}
                    offsetY={imageOffsetY}
                    saving={imageBusy}
                    onScaleChange={setImageScale}
                    onOffsetChange={(x, y) => { setImageOffsetX(x); setImageOffsetY(y) }}
                    onSave={() => void saveOnPage()}
                    onCancel={() => setPlacementSlot(null)}
                  />
                ) : null}
                <span className="chapter-page-number">{page.index + 1}</span>
              </div>
            ))}
          </div>
        ) : preview?.pdf_url ? (
          <div className="chapter-preview-frame">
            <iframe key={`${preview.pdf_url}-${previewKey}`} title={`Pratinjau ${babName}`} src={`${preview.pdf_url}?v=${previewKey}#view=FitH&toolbar=0&navpanes=0`} />
          </div>
        ) : (
          <div className="empty-state">Pratinjau bab belum tersedia.</div>
        )}
        {preview?.total_pages ? <div className="chapter-preview-foot"><span><Check size={11} /> {preview.total_pages} halaman dari template</span><button onClick={() => void refreshPreview(true)} disabled={refreshing}><RefreshCw size={11} /> Render ulang</button></div> : null}
      </div>

      <aside className="chapter-editor card">
        <div className="chapter-panel-head"><div><span className="eyebrow">EDIT TEKS</span><strong>{blocks.length} paragraf</strong></div><Sparkles size={15} /></div>
        <label className="chapter-search"><Search size={13} /><input value={blockQuery} onChange={(event) => { setBlockQuery(event.target.value); setBlockPage(0) }} placeholder="Cari paragraf..." /></label>

        <div className="chapter-block-list">
          {visibleBlocks.map((block) => (
            <button key={block.block_key} className={`chapter-block-item ${block.block_key === selectedBlockKey ? 'active' : ''}`} onClick={() => chooseBlock(block)}>
              <span className="chapter-block-number">{String(block.index).padStart(2, '0')}</span>
              <span className="chapter-block-copy"><strong>{block.text.slice(0, 90) || '(kosong)'}</strong><small>{block.edited ? 'Diedit dari template' : 'Teks template'}</small></span>
              {block.edited && <i className="chapter-edited-dot" />}
            </button>
          ))}
          {!visibleBlocks.length && <div className="chapter-block-empty">{blocks.length ? 'Paragraf tidak ditemukan.' : 'Bab ini tidak memiliki paragraf teks yang dapat diedit.'}</div>}
        </div>

        <div className="chapter-block-pager"><button disabled={safeBlockPage === 0} onClick={() => setBlockPage(safeBlockPage - 1)} aria-label="Paragraf sebelumnya"><ChevronLeft size={13} /></button><span>{filteredBlocks.length ? `${blockStart}–${blockEnd} dari ${filteredBlocks.length}` : '0 paragraf'}</span><button disabled={safeBlockPage >= blockPageCount - 1} onClick={() => setBlockPage(safeBlockPage + 1)} aria-label="Paragraf berikutnya"><ChevronRight size={13} /></button></div>

        {selectedBlock ? (
          <div className="chapter-edit-form">
            <div className="chapter-edit-meta"><span>Paragraf {selectedBlock.index}</span>{selectedBlock.edited && <span className="chapter-edited-badge">Diedit</span>}</div>
            <textarea ref={editTextareaRef} className="textarea-field chapter-edit-textarea" value={editText} onChange={(event) => setEditText(event.target.value)} placeholder="Tulis atau tempel teks paragraf..." />
            <div className="chapter-edit-actions">
              <button className="btn-primary" onClick={() => void saveBlock()} disabled={saving}>{saving ? <LoaderCircle size={13} className="spin" /> : <Check size={13} />} Simpan</button>
              <button className="btn-secondary" onClick={() => void generateBlock()} disabled={generating}>{generating ? <LoaderCircle size={13} className="spin" /> : <Sparkles size={13} />} Teks AI</button>
              <button className="btn-secondary" onClick={openSplitDialog} disabled={saving}>{saving ? <LoaderCircle size={13} className="spin" /> : <FilePlus2 size={13} />} Pindah sisa ke halaman baru</button>
              <button className="btn-quiet" onClick={() => void resetBlock()} disabled={saving || !selectedBlock.edited}>Reset</button>
            </div>
            <details className="chapter-original"><summary>Lihat teks asli template</summary><p>{selectedBlock.original_text}</p></details>
          </div>
        ) : (
          <div className="chapter-block-empty">Pilih paragraf untuk mulai mengedit.</div>
        )}

        <div className="chapter-page-manager">
          <div className="chapter-page-manager-head"><div><span className="eyebrow">HALAMAN TEMPLATE</span><strong>{pageManager?.page_count ?? 0} halaman</strong></div></div>
          <div className="page-manager-list">
            {Array.from({ length: pageManager?.page_count ?? 0 }, (_, index) => {
              const deleted = deletedPageSet.has(index)
              const duplicates = duplicateCount(index)
              const templateId = chapter?.template.template_id ?? ''
              return <div className={`page-manager-item ${deleted ? 'deleted' : ''}`} key={index}>
                <span className="page-manager-number">{String(index + 1).padStart(2, '0')}</span>
                <div className="page-manager-actions">
                  {deleted
                    ? <button onClick={() => void runPageAction(() => api.restoreTemplatePage(project.id, templateId, index), `Halaman ${index + 1} dikembalikan.`)} disabled={pageBusy}>Batalkan</button>
                    : <button onClick={() => void runPageAction(() => api.deleteTemplatePage(project.id, templateId, index), `Halaman ${index + 1} dihapus dari pratinjau.`)} disabled={pageBusy}>Hapus</button>}
                  <button onClick={() => void runPageAction(() => api.duplicateTemplatePage(project.id, templateId, index), `Halaman ${index + 1} diduplikasi.`)} disabled={pageBusy}>{pageBusy ? <LoaderCircle size={11} className="spin" /> : null} Duplikat{duplicates ? ` (${duplicates})` : ''}</button>
                  {duplicates > 0 && <button onClick={() => void runPageAction(() => api.undoTemplateDuplicate(project.id, templateId, index), `Duplikat halaman ${index + 1} dikurangi.`)} disabled={pageBusy}>Kurangi</button>}
                </div>
              </div>
            })}
          </div>
          <small className="page-manager-note">Ini halaman asli template. Halaman tambahan punya tombol hapus sendiri di bagian bawah.</small>
        </div>

        <div className="chapter-extras">
          <div className="chapter-extras-head"><div><span className="eyebrow">HALAMAN TAMBAHAN</span><strong>{extraPages.length} halaman</strong></div><button className="btn-secondary" onClick={openNewExtraPage}><FilePlus2 size={13} /> Tambah</button></div>
          {extraPages.map((extra) => <div className="chapter-extra-item" key={extra.extra_id}><span><strong>{extra.title || 'Lanjutan'}</strong><small>{extra.side === 'left' ? 'Kiri' : 'Kanan'} · {extra.after_page != null && extra.after_page >= 0 ? `setelah hlm ${extra.after_page + 1}` : 'akhir bab'} · {extra.content.length} karakter</small></span><button onClick={() => openEditExtraPage(extra)}>Edit</button><button onClick={() => void deleteExtraPage(extra)} aria-label="Hapus halaman tambahan"><Trash2 size={12} /></button></div>)}
          {!extraPages.length && <p className="chapter-table-empty">Belum ada halaman tambahan. Saat teks meluber, pindahkan sisa teks ke halaman baru.</p>}
        </div>

        <div className="chapter-images">
          <div className="chapter-images-head"><div><span className="eyebrow">GAMBAR & GRAFIK</span><strong>{images.length} slot</strong></div></div>
          {images.length ? images.map((image) => (
            <button key={image.image_key} className={`chapter-image-item ${image.overridden ? 'edited' : ''}`} onClick={() => openImage(image)}>
              {(() => {
                const thumb = image.overridden && image.source_url && isPreviewImage(image.source_url) ? image.source_url : image.preview_url
                return thumb ? <img className="chapter-image-thumb" src={thumb} alt="" loading="lazy" /> : <span className="stat-icon stat-sage"><ImagePlus size={14} /></span>
              })()}
              <span><strong>{image.name || image.image_key}</strong><small>{image.overridden ? 'Sudah diganti' : (image.kind === 'PDF' ? 'Grafik/PDF template' : 'Gambar template')}</small></span>
              <span className="chapter-image-action">Ganti</span>
            </button>
          )) : <p className="chapter-table-empty">Bab ini tidak punya slot gambar/grafik yang bisa diganti.</p>}
        </div>

        <div className="chapter-tables">
          <div className="chapter-tables-head"><div><span className="eyebrow">TABEL BAB INI</span><strong>{chapter?.tables.length ?? 0} tabel</strong></div>{onOpenTables && <button className="btn-quiet" onClick={onOpenTables}>Kelola <ArrowRight size={12} /></button>}</div>
          {chapter?.tables.length ? chapter.tables.slice(0, 6).map((table) => (
            <button key={table.table_id} className="chapter-table-item" onClick={onOpenTables}>
              <span className="stat-icon stat-gold"><FileSpreadsheet size={14} /></span>
              <span><strong>{table.title}</strong><small>{table.row_count} baris · {table.columns.length} kolom</small></span>
            </button>
          )) : <p className="chapter-table-empty">Belum ada tabel untuk bab ini. Tabel mengikuti isian di menu Data tabel.</p>}
          {chapter?.tables && chapter.tables.length > 6 && <small className="chapter-table-more">+{chapter.tables.length - 6} tabel lainnya di Data tabel</small>}
        </div>

        <div className="chapter-chart">
          <div className="chapter-chart-head"><div><span className="eyebrow">GRAFIK DARI TABEL</span><strong>Buat grafik tanpa AI</strong></div></div>
          {chapter?.tables.length ? (
            <>
              <label className="chapter-chart-field"><span>Tabel</span><select value={chartTableId} onChange={(event) => setChartTableId(event.target.value)}>{chapter.tables.map((table) => <option key={table.table_id} value={table.table_id}>{table.title}</option>)}</select></label>
              <div className="chapter-chart-types">
                {([{ id: 'bar', label: 'Batang' }, { id: 'line', label: 'Garis' }, { id: 'pie', label: 'Donat' }] as const).map((item) => <button key={item.id} className={chartType === item.id ? 'active' : ''} onClick={() => setChartType(item.id)}>{item.label}</button>)}
              </div>
              <div className="chapter-chart-columns">
                <label><span>Kategori (X)</span><select value={chartX} onChange={(event) => setChartX(event.target.value)}>{chartColumns.map((column) => <option key={column}>{column}</option>)}</select></label>
                <label><span>Nilai (Y)</span><select value={chartY} onChange={(event) => setChartY(event.target.value)}>{chartColumns.map((column) => <option key={column}>{column}</option>)}</select></label>
              </div>
              <button className="btn-primary" onClick={() => void generateChart()} disabled={chartLoading}>{chartLoading ? <LoaderCircle size={13} className="spin" /> : <FileSpreadsheet size={13} />} Buat grafik</button>
              {chartSvg && <div className="chapter-chart-preview" dangerouslySetInnerHTML={{ __html: chartSvg }} />}
              {chartSvg && images.length > 0 && <div className="chapter-chart-install"><span className="field-label">Ganti grafik di slot template</span><select value={chartSlotKey} onChange={(event) => setChartSlotKey(event.target.value)}>{images.map((image) => <option key={image.image_key} value={image.image_key}>{image.name} {image.kind ? `(${image.kind})` : ''}</option>)}</select><button className="btn-secondary" onClick={() => void installChart()} disabled={!chartAssetId || !chartSlotKey || imageBusy}>{imageBusy ? <LoaderCircle size={13} className="spin" /> : <ImagePlus size={13} />} Hapus grafik lama & pasang grafik ini</button></div>}
            </>
          ) : <p className="chapter-table-empty">Belum ada tabel untuk dibuat grafik.</p>}
        </div>
      </aside>

      {imageSlot && <div className="modal-backdrop" onMouseDown={(event) => { if (event.target === event.currentTarget && !imageBusy) setImageSlot(null) }}>
        <section className="modal-card image-replace-modal" role="dialog" aria-modal="true" aria-labelledby="image-replace-title">
          <div className="modal-header"><div><span className="eyebrow">GANTI GAMBAR/GRAFIK</span><h2 className="modal-title" id="image-replace-title">{imageSlot.name || 'Gambar bab'}</h2><p className="modal-copy">Ambil gambar dari perangkat, buat dengan AI, atau pasang grafik yang baru dibuat.</p></div><button className="modal-close" onClick={() => setImageSlot(null)} disabled={imageBusy} aria-label="Tutup"><X size={16} /></button></div>
          <div className="modal-body image-replace-body">
            <div className="image-replace-preview">
              <div className="image-replace-preview-head"><span className="field-label">Gambar di template</span><span className={`image-replace-badge ${imageSlot.overridden ? 'edited' : ''}`}>{imageSlot.overridden ? 'Sudah diganti' : 'Belum diganti'}</span></div>
              {imageSlot.preview_url
                ? <div className="image-replace-preview-frame"><img src={imageSlot.preview_url} alt={imageSlot.name || 'Gambar template'} /></div>
                : <div className="image-replace-preview-empty"><ImagePlus size={18} /><span>{imageSlot.name || imageSlot.image_key}</span><small>Pratinjau belum tersedia</small></div>}
              {imageSlot.overridden && imageSlot.source_url && isPreviewImage(imageSlot.source_url) && <div className="image-replace-current"><span className="field-label">Gambar sekarang</span><img src={imageSlot.source_url} alt="Gambar sekarang" /></div>}
              {imageSlot.overridden && (!imageSlot.source_url || !isPreviewImage(imageSlot.source_url)) && <small className="image-replace-preview-meta">Hasil PDF/grafik terbaru terlihat di kanvas di bawah.</small>}
              <small className="image-replace-preview-meta">{imageSlot.name}{imageSlot.page != null && imageSlot.page >= 0 ? ` · halaman ${imageSlot.page + 1}` : ''}</small>
            </div>
            {(imageSlot.kind ?? '').toUpperCase() === 'PDF' && imageSlot.overridden && imageSlot.source_url && imageSlot.page !== undefined && imageSlot.page >= 0 && <button className="btn-primary image-onpage-button" onClick={() => { const target = imageSlot.page ?? 0; setPlacementSlot(imageSlot); setImageSlot(null); window.setTimeout(() => document.getElementById(`chapter-page-${target}`)?.scrollIntoView({ behavior: 'smooth', block: 'center' }), 60) }} disabled={imageBusy}><ImagePlus size={13} /> Atur langsung di halaman</button>}
            <div className="image-replace-section"><span className="field-label">Dari perangkat</span><input type="file" accept="image/png,image/jpeg,image/webp,image/gif,image/svg+xml" onChange={(event) => setImageFile(event.target.files?.[0] ?? null)} /><button className="btn-secondary" onClick={() => void uploadImage()} disabled={!imageFile || imageBusy}>{imageBusy ? <LoaderCircle size={13} className="spin" /> : <ImagePlus size={13} />} Unggah dan pasang</button></div>
            <div className="image-replace-section"><span className="field-label">Generate AI</span><textarea className="textarea-field" value={imagePrompt} onChange={(event) => setImagePrompt(event.target.value)} /><div className="image-replace-row"><select className="select-field" value={imageKind} onChange={(event) => setImageKind(event.target.value as 'cover' | 'divider')}><option value="cover">Cover</option><option value="divider">Pembatas bab</option></select><button className="btn-primary" onClick={() => void generateImage()} disabled={imageBusy || !imagePrompt.trim()}>{imageBusy ? <LoaderCircle size={13} className="spin" /> : <Sparkles size={13} />} Generate dan pasang</button></div></div>
            {(imageSlot.kind ?? '').toUpperCase() === 'PDF' && imageSlot.source_url && imageSlot.width && imageSlot.height ? (
              <ImagePlacementCanvas
                sourceUrl={imageSlot.source_url}
                frameWidth={imageSlot.width}
                frameHeight={imageSlot.height}
                scale={imageScale}
                offsetX={imageOffsetX}
                offsetY={imageOffsetY}
                onScaleChange={setImageScale}
                onOffsetChange={(x, y) => { setImageOffsetX(x); setImageOffsetY(y) }}
              />
            ) : null}
            {(imageSlot.kind ?? '').toUpperCase() === 'PDF' && <div className="image-replace-section">
              <span className="field-label">Atur posisi dalam frame</span>
              <label className="image-slider"><span>Zoom</span><input type="range" min="50" max="250" value={Math.round(imageScale * 100)} onChange={(event) => setImageScale(Number(event.target.value) / 100)} /><b>{Math.round(imageScale * 100)}%</b></label>
              <label className="image-slider"><span>Geser X</span><input type="range" min="-250" max="250" value={imageOffsetX} onChange={(event) => setImageOffsetX(Number(event.target.value))} /><b>{Math.round(imageOffsetX)}</b></label>
              <label className="image-slider"><span>Geser Y</span><input type="range" min="-250" max="250" value={imageOffsetY} onChange={(event) => setImageOffsetY(Number(event.target.value))} /><b>{Math.round(imageOffsetY)}</b></label>
              <small className="image-slider-note">Zoom &gt;100% memperbesar; geser untuk memilih bagian yang terlihat. Klik Simpan posisi untuk menerapkan.</small>
              {imageSlot.overridden && imageSlot.has_source && <button className="btn-secondary" onClick={() => void saveImageTransform()} disabled={imageBusy}>{imageBusy ? <LoaderCircle size={13} className="spin" /> : <ImagePlus size={13} />} Simpan posisi</button>}
              {imageSlot.overridden && !imageSlot.has_source && <small className="image-slider-note">Override lama belum punya sumber. Ganti ulang gambar/grafik ini untuk mengaktifkan atur posisi.</small>}
            </div>}
            <div className="modal-footer"><button className="btn-secondary" onClick={() => setImageSlot(null)} disabled={imageBusy}>Batal</button>{imageSlot.overridden && <button className="btn-quiet" onClick={() => void resetImage()} disabled={imageBusy}>Reset gambar</button>}</div>
          </div>
        </section>
      </div>}

      {splitOpen && <div className="modal-backdrop" onMouseDown={(event) => { if (event.target === event.currentTarget && !splitBusy) setSplitOpen(false) }}>
        <section className="modal-card split-modal" role="dialog" aria-modal="true" aria-labelledby="split-title">
          <div className="modal-header"><div><span className="eyebrow">PISAHKAN TEKS</span><h2 className="modal-title" id="split-title">Pindahkan sisa ke halaman baru</h2><p className="modal-copy">Bagian atas tetap di halaman ini. Bagian bawah dipindah ke halaman baru setelah halaman {splitPage + 1}, di sisi {splitSide === 'left' ? 'kiri' : 'kanan'} mengikuti layout.</p></div><button className="modal-close" onClick={() => setSplitOpen(false)} disabled={splitBusy} aria-label="Tutup"><X size={16} /></button></div>
          <div className="modal-body split-body">
            <label><span className="field-label">Tetap di halaman ini</span><textarea className="textarea-field split-textarea" value={splitBefore} onChange={(event) => setSplitBefore(event.target.value)} /></label>
            <label><span className="field-label">Pindah ke halaman baru</span><textarea className="textarea-field split-textarea" value={splitAfter} onChange={(event) => setSplitAfter(event.target.value)} /></label>
            <div className="modal-footer"><button className="btn-secondary" onClick={() => setSplitOpen(false)} disabled={splitBusy}>Batal</button><button className="btn-primary" onClick={() => void confirmSplit()} disabled={splitBusy}>{splitBusy ? <LoaderCircle size={13} className="spin" /> : <FilePlus2 size={13} />} Pindahkan</button></div>
          </div>
        </section>
      </div>}

      {extraFormOpen && <div className="modal-backdrop" onMouseDown={(event) => { if (event.target === event.currentTarget && !extraBusy) setExtraFormOpen(false) }}>
        <section className="modal-card extra-page-modal" role="dialog" aria-modal="true" aria-labelledby="extra-page-title">
          <div className="modal-header"><div><span className="eyebrow">HALAMAN TAMBAHAN</span><h2 className="modal-title" id="extra-page-title">{editingExtraId ? 'Edit halaman lanjutan' : 'Halaman baru'}</h2><p className="modal-copy">Halaman baru ditambahkan di akhir bab; teks ditempatkan di sisi kiri/kanan sesuai layout.</p></div><button className="modal-close" onClick={() => setExtraFormOpen(false)} disabled={extraBusy} aria-label="Tutup"><X size={16} /></button></div>
          <div className="modal-body extra-page-body">
            <label><span className="field-label">Judul</span><input className="input-field" value={extraTitle} onChange={(event) => setExtraTitle(event.target.value)} /></label>
            <label><span className="field-label">Posisi teks</span><select className="select-field" value={extraSide} onChange={(event) => setExtraSide(event.target.value as 'left' | 'right')}><option value="right">Kanan</option><option value="left">Kiri</option></select></label>
            <label><span className="field-label">Sisipkan setelah</span><select className="select-field" value={extraAfterPage} onChange={(event) => setExtraAfterPage(Number(event.target.value))}><option value={-1}>Akhir bab</option>{(layout?.pages ?? []).map((_, index) => <option key={index} value={index}>Halaman {index + 1}</option>)}</select></label>
            <label><span className="field-label">Isi halaman</span><textarea className="textarea-field extra-page-textarea" value={extraContent} onChange={(event) => setExtraContent(event.target.value)} placeholder="Tulis lanjutan ulasan/penjelasan teknis..." /></label>
            <div className="modal-footer"><button className="btn-secondary" onClick={() => setExtraFormOpen(false)} disabled={extraBusy}>Batal</button>{editingExtraId && <button className="btn-quiet" onClick={() => { const extra = extraPages.find((item) => item.extra_id === editingExtraId); if (extra) void deleteExtraPage(extra) }} disabled={extraBusy}>Hapus</button>}<button className="btn-primary" onClick={() => void saveExtraPage()} disabled={extraBusy}>{extraBusy ? <LoaderCircle size={13} className="spin" /> : <Check size={13} />} Simpan</button></div>
          </div>
        </section>
      </div>}

      {(notice || error) && <div className={`chapter-notice ${error ? 'warning' : ''}`} role="status">{error ? <AlertCircle size={14} /> : <Check size={14} />}{error || notice}<button onClick={() => { setNotice(''); setError('') }} aria-label="Tutup"><X size={13} /></button></div>}
    </div>
  )
}
