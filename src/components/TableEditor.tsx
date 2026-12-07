import { useEffect, useMemo, useRef, useState, type ChangeEvent, type KeyboardEvent } from 'react'
import { AlertCircle, ArrowDownToLine, ArrowRight, Check, ChevronDown, ChevronLeft, ChevronRight, CirclePlus, Database, FileSpreadsheet, LoaderCircle, MoreHorizontal, Plus, RefreshCw, Search, Trash2, Upload, X } from 'lucide-react'
import { api } from '../lib/api'
import { errorMessage } from '../lib/format'
import type { ColumnDef, Project, TableDetail, TableSummary, Template } from '../types'

type TableRow = Record<string, string>

type TableEditorProps = {
  project: Project
  onChanged: () => void
  onNext: () => void
}

const TABLE_PAGE_SIZE = 8
const MANUAL_GROUP = '__manual__'

function columnsFromDetail(detail: TableDetail | null): ColumnDef[] {
  if (!detail) return []
  if (detail.column_defs?.length) return detail.column_defs
  return detail.headers.map((header, index) => ({ key: `kolom_${index}`, label: header }))
}

function rowsFromDetail(detail: TableDetail): TableRow[] {
  const columns = columnsFromDetail(detail)
  return detail.rows.map((row) => Object.fromEntries(columns.map((column, index) => [column.key, row[index] ?? ''])))
}

export default function TableEditor({ project, onChanged, onNext }: TableEditorProps) {
  const [tables, setTables] = useState<TableSummary[]>([])
  const [templates, setTemplates] = useState<Template[]>([])
  const [activeTableId, setActiveTableId] = useState<string | null>(null)
  const [detail, setDetail] = useState<TableDetail | null>(null)
  const [rows, setRows] = useState<TableRow[]>([])
  const [query, setQuery] = useState('')
  const [loading, setLoading] = useState(true)
  const [loadingDetail, setLoadingDetail] = useState(false)
  const [notice, setNotice] = useState('')
  const [isImportOpen, setIsImportOpen] = useState(false)
  const [workbook, setWorkbook] = useState<File | null>(null)
  const [sheetName, setSheetName] = useState('')
  const [importing, setImporting] = useState(false)
  const [rowToDelete, setRowToDelete] = useState<number | null>(null)
  const [busy, setBusy] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [selectedTableIds, setSelectedTableIds] = useState<string[]>([])
  const [importMode, setImportMode] = useState<'new' | 'single' | 'bulk'>('new')
  const [importTarget, setImportTarget] = useState<{ table_id: string; title: string } | null>(null)
  const [createMissing, setCreateMissing] = useState(false)
  const [downloading, setDownloading] = useState(false)
  const [tableQuery, setTableQuery] = useState('')
  const [pickerPage, setPickerPage] = useState(0)
  const [selectedTemplateId, setSelectedTemplateId] = useState('')
  const fileInputRef = useRef<HTMLInputElement>(null)

  const columns = useMemo(() => columnsFromDetail(detail), [detail])
  const visibleRows = useMemo(
    () => rows.filter((row) => Object.values(row).some((value) => value.toLowerCase().includes(query.toLowerCase()))),
    [query, rows],
  )
  const groupOf = (table: TableSummary) => table.source_template_id || MANUAL_GROUP
  const tablesForBab = useMemo(
    () => tables.filter((table) => groupOf(table) === selectedTemplateId),
    [tables, selectedTemplateId],
  )
  const filteredTables = useMemo(
    () => tablesForBab.filter((table) => table.title.toLowerCase().includes(tableQuery.trim().toLowerCase())),
    [tablesForBab, tableQuery],
  )
  const babOptions = useMemo(() => {
    const counts = new Map<string, number>()
    for (const table of tables) {
      const key = groupOf(table)
      counts.set(key, (counts.get(key) ?? 0) + 1)
    }
    const options = [...templates]
      .filter((template) => counts.has(template.id))
      .sort((a, b) => a.sort_order - b.sort_order)
      .map((template) => ({
        id: template.id,
        label: template.file_name.replace(/\.(indd|idml|docx|zip)$/i, ''),
        count: counts.get(template.id) ?? 0,
        sort: template.sort_order,
      }))
    if (counts.has(MANUAL_GROUP)) {
      options.push({ id: MANUAL_GROUP, label: 'Impor manual / tanpa bab', count: counts.get(MANUAL_GROUP) ?? 0, sort: 9999 })
    }
    return options
  }, [tables, templates])
  const selectedBab = babOptions.find((option) => option.id === selectedTemplateId)
  const tablePageCount = Math.max(1, Math.ceil(filteredTables.length / TABLE_PAGE_SIZE))
  const safePickerPage = Math.min(pickerPage, tablePageCount - 1)
  const pagedTables = filteredTables.slice(safePickerPage * TABLE_PAGE_SIZE, (safePickerPage + 1) * TABLE_PAGE_SIZE)
  const pickerStart = filteredTables.length ? safePickerPage * TABLE_PAGE_SIZE + 1 : 0
  const pickerEnd = Math.min((safePickerPage + 1) * TABLE_PAGE_SIZE, filteredTables.length)

  useEffect(() => {
    const active = tables.find((table) => table.table_id === activeTableId)
    if (active) setSelectedTemplateId(groupOf(active))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeTableId, tables])

  useEffect(() => {
    if (!activeTableId) return
    const index = filteredTables.findIndex((table) => table.table_id === activeTableId)
    if (index >= 0) setPickerPage(Math.floor(index / TABLE_PAGE_SIZE))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeTableId, filteredTables])

  useEffect(() => {
    let alive = true
    setLoading(true)
    setTables([])
    setTemplates([])
    setDetail(null)
    setRows([])
    setActiveTableId(null)
    setSelectedTemplateId('')
    setSelectedTableIds([])
    Promise.all([api.listTables(project.id), api.listTemplates(project.id)])
      .then(async ([list, templateList]) => {
        if (!alive) return
        setTables(list)
        setTemplates(templateList)
        if (!list.length) return
        const first = await api.getTable(project.id, list[0].table_id)
        if (!alive) return
        setActiveTableId(list[0].table_id)
        setDetail(first)
        setRows(rowsFromDetail(first))
      })
      .catch((error) => { if (alive) notify(errorMessage(error), 6000) })
      .finally(() => { if (alive) setLoading(false) })
    return () => { alive = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [project.id])

  function notify(message: string, timeout = 4000) {
    setNotice(message)
    if (timeout > 0) window.setTimeout(() => setNotice((current) => current === message ? '' : current), timeout)
  }

  function toggleSelect(tableId: string) {
    setSelectedTableIds((current) => current.includes(tableId) ? current.filter((id) => id !== tableId) : [...current, tableId])
  }

  function toggleSelectVisible() {
    const visibleIds = filteredTables.map((table) => table.table_id)
    const allSelected = visibleIds.length > 0 && visibleIds.every((id) => selectedTableIds.includes(id))
    setSelectedTableIds((current) => allSelected
      ? current.filter((id) => !visibleIds.includes(id))
      : Array.from(new Set([...current, ...visibleIds])))
  }

  function openImportNew() {
    setImportMode('new')
    setImportTarget(null)
    setWorkbook(null)
    setSheetName('')
    setIsImportOpen(true)
  }

  function openImportSingle(table: { table_id: string; title: string }) {
    setImportMode('single')
    setImportTarget(table)
    setWorkbook(null)
    setSheetName('')
    setIsImportOpen(true)
  }

  function openImportBulk() {
    setImportMode('bulk')
    setImportTarget(null)
    setWorkbook(null)
    setSheetName('')
    setCreateMissing(false)
    setIsImportOpen(true)
  }

  async function downloadActiveTemplate() {
    if (!detail || downloading) {
      if (!detail) notify('Pilih tabel terlebih dahulu.')
      return
    }
    setDownloading(true)
    try {
      await api.downloadTableTemplate(project.id, detail.table_id)
      notify(`Template “${detail.title}” diunduh.`)
    } catch (error) {
      notify(errorMessage(error), 6000)
    } finally {
      setDownloading(false)
    }
  }

  async function downloadSelectedTemplates() {
    if (!selectedTableIds.length) {
      notify('Centang beberapa tabel dulu untuk diunduh sekaligus.')
      return
    }
    setDownloading(true)
    try {
      await api.downloadTableTemplates(project.id, selectedTableIds)
      notify(`${selectedTableIds.length} template tabel diunduh dalam satu file Excel.`)
    } catch (error) {
      notify(errorMessage(error), 6000)
    } finally {
      setDownloading(false)
    }
  }

  function selectBab(templateId: string) {
    setSelectedTemplateId(templateId)
    setTableQuery('')
    setPickerPage(0)
    const first = tables.find((table) => (table.source_template_id || MANUAL_GROUP) === templateId)
    if (first && first.table_id !== activeTableId) void selectTable(first.table_id)
  }

  async function selectTable(tableId: string) {
    if (tableId === activeTableId && detail) return
    setLoadingDetail(true)
    setQuery('')
    try {
      const next = await api.getTable(project.id, tableId)
      setActiveTableId(tableId)
      setDetail(next)
      setRows(rowsFromDetail(next))
    } catch (error) {
      notify(errorMessage(error), 6000)
    } finally {
      setLoadingDetail(false)
    }
  }

  async function reloadDetail(tableId = activeTableId) {
    if (!tableId) return
    const next = await api.getTable(project.id, tableId)
    setDetail(next)
    setRows(rowsFromDetail(next))
    setTables((current) => current.map((table) => table.table_id === next.table_id ? { ...table, row_count: next.row_count } : table))
  }

  function updateCell(rowIndex: number, key: string, value: string) {
    setRows((current) => current.map((row, index) => index === rowIndex ? { ...row, [key]: value } : row))
  }

  async function commitCell(rowIndex: number, key: string, value: string) {
    if (!detail) return
    const column = columns.find((item) => item.key === key)
    if (!column) return
    try {
      await api.updateCell(project.id, detail.table_id, rowIndex, column.label, value)
      notify('Perubahan sel tersimpan ke server.')
    } catch (error) {
      notify(errorMessage(error), 6000)
      try {
        await reloadDetail(detail.table_id)
      } catch {
        // Keep the optimistic value when the reload also fails.
      }
    }
  }

  async function addRow() {
    if (!detail || busy) return
    setBusy(true)
    try {
      await api.addRow(project.id, detail.table_id)
      await reloadDetail(detail.table_id)
      notify('Baris kosong ditambahkan dan tersimpan di server.')
    } catch (error) {
      notify(errorMessage(error), 6000)
    } finally {
      setBusy(false)
    }
  }

  async function confirmDeleteRow() {
    if (rowToDelete === null || !detail || busy) return
    setBusy(true)
    try {
      await api.deleteRow(project.id, detail.table_id, rowToDelete)
      await reloadDetail(detail.table_id)
      setRowToDelete(null)
      notify('Baris dihapus dari server.')
    } catch (error) {
      notify(errorMessage(error), 6000)
    } finally {
      setBusy(false)
    }
  }

  function handleFileChange(event: ChangeEvent<HTMLInputElement>) {
    const file = event.currentTarget.files?.[0]
    if (!file) return
    if (!file.name.toLowerCase().endsWith('.xlsx')) {
      notify('Pilih file Excel dengan format .xlsx.', 5000)
      event.currentTarget.value = ''
      return
    }
    setWorkbook(file)
    setNotice('')
  }

  async function applyImportedTables(list: TableSummary[], preferredId?: string) {
    setTables(list)
    const nextId = preferredId && list.some((table) => table.table_id === preferredId)
      ? preferredId
      : activeTableId && list.some((table) => table.table_id === activeTableId)
        ? activeTableId
        : list[0]?.table_id ?? null
    if (nextId) {
      const next = await api.getTable(project.id, nextId)
      setActiveTableId(nextId)
      setDetail(next)
      setRows(rowsFromDetail(next))
    } else {
      setActiveTableId(null)
      setDetail(null)
      setRows([])
    }
  }

  async function importSheet() {
    if (!workbook) {
      notify('Pilih file Excel terlebih dahulu.')
      return
    }
    setImporting(true)
    try {
      if (importMode === 'bulk') {
        const result = await api.importTableTemplates(project.id, workbook, createMissing)
        await applyImportedTables(result.tables)
        setIsImportOpen(false)
        setWorkbook(null)
        setSheetName('')
        onChanged()
        const parts: string[] = []
        if (result.updated) parts.push(`${result.updated} tabel diperbarui.`)
        if (result.created) parts.push(`${result.created} tabel baru dibuat.`)
        if (result.skipped) parts.push(`${result.skipped} sheet dilewati.`)
        if (!parts.length) parts.push('Tidak ada tabel yang diperbarui.')
        if (result.messages.length) parts.push(result.messages.slice(0, 2).join(' · '))
        notify(parts.join(' '), 7000)
        return
      }
      if (importMode === 'single' && importTarget) {
        const result = await api.importTableInto(project.id, importTarget.table_id, workbook, sheetName)
        const list = await api.listTables(project.id)
        await applyImportedTables(list, result.table_id)
        setIsImportOpen(false)
        setWorkbook(null)
        setSheetName('')
        onChanged()
        notify(`${result.row_count} baris memperbarui tabel “${result.title}”.`, 5000)
        return
      }
      const result = await api.importTable(project.id, workbook, sheetName)
      const list = await api.listTables(project.id)
      await applyImportedTables(list, result.table_id)
      setIsImportOpen(false)
      setWorkbook(null)
      setSheetName('')
      onChanged()
      notify(`${result.row_count} baris dari “${result.title}” tersimpan di server.`, 5000)
    } catch (error) {
      notify(errorMessage(error), 6000)
    } finally {
      setImporting(false)
    }
  }

  async function syncFromTemplates() {
    if (syncing) return
    setSyncing(true)
    try {
      const result = await api.extractTables(project.id)
      const list = await api.listTables(project.id)
      setTables(list)
      const nextId = activeTableId && list.some((table) => table.table_id === activeTableId)
        ? activeTableId
        : list[0]?.table_id ?? null
      if (nextId) {
        const next = await api.getTable(project.id, nextId)
        setActiveTableId(nextId)
        setDetail(next)
        setRows(rowsFromDetail(next))
      } else {
        setActiveTableId(null)
        setDetail(null)
        setRows([])
      }
      onChanged()
      const parts: string[] = []
      if (result.created) parts.push(`${result.created} tabel dibaca dari template.`)
      if (result.removed) parts.push(`${result.removed} tabel lama dibersihkan.`)
      if (!result.created && !result.removed) parts.push('Semua tabel template sudah tersinkron.')
      if (result.messages.length) parts.push(result.messages.join(' · '))
      notify(parts.join(' '), 7000)
    } catch (error) {
      notify(errorMessage(error), 6000)
    } finally {
      setSyncing(false)
    }
  }

  function downloadCSV() {
    if (!detail) return
    const allRows = [detail.headers, ...detail.rows]
    const content = allRows
      .map((row) => row.map((cell) => `"${cell.replace(/"/g, '""')}"`).join(','))
      .join('\n')
    const blob = new Blob([`\ufeff${content}`], { type: 'text/csv;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const anchor = document.createElement('a')
    anchor.href = url
    anchor.download = `${detail.title || 'tabel'}.csv`
    anchor.click()
    URL.revokeObjectURL(url)
    notify('CSV diunduh dari data server.')
  }

  function commitWithEnter(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === 'Enter') event.currentTarget.blur()
  }

  const columnWidth = `${Math.max(180, Math.floor(900 / Math.max(1, columns.length)))}px`

  return (
    <section className="page-content table-editor-page">
      <div className="table-page-heading" data-animate><div><div className="eyebrow">RUANG KERJA <span>·</span> {project.title}</div><h1 className="page-title">Data yang <em>bercerita.</em></h1><p className="page-description">Rapikan angka, tambahkan konteks, dan pastikan setiap detail siap masuk ke halaman publikasi.</p></div><div className="table-heading-actions"><button className="btn-secondary" onClick={() => notify('Semua perubahan sel tersimpan otomatis ke server.')}>Simpan draf</button><button className="btn-secondary" onClick={() => void syncFromTemplates()} disabled={syncing}>{syncing ? <LoaderCircle size={14} className="spin" /> : <RefreshCw size={14} />} Baca dari template</button><button className="btn-secondary" onClick={() => void downloadActiveTemplate()} disabled={!detail || downloading}>{downloading ? <LoaderCircle size={14} className="spin" /> : <ArrowDownToLine size={14} />} Template tabel</button><button className="btn-secondary" onClick={() => void downloadSelectedTemplates()} disabled={!selectedTableIds.length || downloading}><FileSpreadsheet size={14} /> Unduh terpilih ({selectedTableIds.length})</button><button className="btn-secondary" onClick={openImportBulk}><Upload size={14} /> Unggah template</button><button className="btn-primary" onClick={openImportNew}><Upload size={14} /> Impor baru</button></div></div>

      <div className="table-overview" data-animate><div className="table-overview-icon"><Database size={17} /></div><div className="table-overview-copy"><strong>{tables.length} dataset publikasi</strong><small>{selectedBab ? `Bab aktif: ${selectedBab.label} · ${selectedBab.count} tabel` : 'Pilih bab untuk melihat tabel'}</small></div><div className="table-overview-divider" /><span><b>{rows.length}</b> baris terpilih</span><span><b>{columns.length}</b> kolom</span><button aria-label="Opsi tabel"><MoreHorizontal size={17} /></button></div>

      <div className="table-workspace-layout" data-animate>
        <aside className="table-picker card">
          <div className="table-picker-head"><div><span className="eyebrow">DAFTAR TABEL</span><strong>{tablesForBab.length} tabel</strong></div><div className="table-picker-head-actions"><button className="table-select-all" onClick={toggleSelectVisible} disabled={!filteredTables.length}>{filteredTables.length > 0 && filteredTables.every((table) => selectedTableIds.includes(table.table_id)) ? 'Batal pilih' : 'Pilih semua'}</button><button className="add-sheet-button" onClick={openImportNew} aria-label="Tambah tabel"><Plus size={14} /></button></div></div>
          {babOptions.length > 0 && <label className="table-bab-select"><span className="eyebrow">PILIH BAB</span><span className="table-bab-select-wrap"><select value={selectedTemplateId} onChange={(event) => selectBab(event.target.value)}>{babOptions.map((option) => <option key={option.id} value={option.id}>{option.label} · {option.count} tabel</option>)}</select><ChevronDown size={13} /></span></label>}
          <label className="table-search table-picker-search"><Search size={13} /><input value={tableQuery} onChange={(event) => { setTableQuery(event.target.value); setPickerPage(0) }} placeholder="Cari tabel di bab ini..." /></label>
          <div className="table-picker-list">
            {pagedTables.map((table) => { const absoluteIndex = filteredTables.findIndex((item) => item.table_id === table.table_id) + 1; const selected = selectedTableIds.includes(table.table_id); return <div key={table.table_id} className={`table-picker-row ${table.table_id === activeTableId ? 'active' : ''}`}><button type="button" className={`table-picker-check ${selected ? 'checked' : ''}`} onClick={() => toggleSelect(table.table_id)} aria-label={`Pilih ${table.title}`} aria-pressed={selected}>{selected && <Check size={11} />}</button><button className={`table-picker-item ${table.table_id === activeTableId ? 'active' : ''}`} onClick={() => void selectTable(table.table_id)}><span className="table-picker-number">{String(absoluteIndex).padStart(2, '0')}</span><span className="table-picker-copy"><strong>{table.title}</strong><small>{table.row_count} baris · {table.columns.length} kolom</small></span><ChevronRight size={13} /></button></div> })}
            {!pagedTables.length && <div className="table-picker-empty">{tables.length ? 'Tabel tidak ditemukan.' : 'Belum ada tabel.'}</div>}
          </div>
          <div className="table-picker-footer"><button disabled={safePickerPage === 0} onClick={() => setPickerPage(safePickerPage - 1)} aria-label="Halaman sebelumnya"><ChevronLeft size={14} /></button><span>{filteredTables.length ? `${pickerStart}–${pickerEnd} dari ${filteredTables.length}` : '0 tabel'}</span><button disabled={safePickerPage >= tablePageCount - 1} onClick={() => setPickerPage(safePickerPage + 1)} aria-label="Halaman berikutnya"><ChevronRight size={14} /></button></div>
        </aside>

        <div className="table-workspace-card card">
        <div className="table-card-header"><div className="table-title-group"><span className="table-sheet-icon"><FileSpreadsheet size={16} /></span><div><h2>{detail?.title ?? (loading ? 'Memuat tabel…' : 'Belum ada tabel')}</h2><p>{detail ? `${columns.length} kolom · ${rows.length} baris · tersimpan di server` : 'Impor file .xlsx untuk mulai mengelola data.'}</p></div></div><div className="table-card-actions"><label className="table-search"><Search size={13} /><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Cari dalam tabel..." disabled={!detail} /></label><button className="table-tool-button" onClick={() => void downloadActiveTemplate()} disabled={!detail || downloading} title="Unduh template tabel" aria-label="Unduh template tabel"><ArrowDownToLine size={14} /></button><button className="table-tool-button" onClick={() => detail && openImportSingle({ table_id: detail.table_id, title: detail.title })} disabled={!detail} title="Unggah template tabel" aria-label="Unggah template tabel"><Upload size={14} /></button><button className="table-more-button" aria-label="Opsi data"><MoreHorizontal size={16} /></button></div></div>
        <div className="data-grid-scroll">
          {loading || loadingDetail ? <div className="empty-state"><LoaderCircle size={16} className="spin" /> Memuat data dari server…</div> : detail ? (
            <table className="data-grid"><colgroup><col style={{ width: '42px' }} />{columns.map((column) => <col key={column.key} style={{ width: columnWidth }} />)}<col style={{ width: '34px' }} /></colgroup><thead><tr><th className="row-number-heading">#</th>{columns.map((column, columnIndex) => <th key={column.key}><span>{column.label}</span>{columnIndex === 0 && <ChevronDown size={11} />}</th>)}<th className="action-heading" /></tr></thead><tbody>
              {visibleRows.map((row) => { const index = rows.indexOf(row); return <tr key={`${detail.table_id}-${index}`}><td className="row-number-cell">{String(index + 1).padStart(2, '0')}</td>{columns.map((column) => <td key={column.key} className={column.label.toLowerCase() === 'status' ? 'status-cell' : ''}><input aria-label={`${column.label}, baris ${index + 1}`} value={row[column.key] ?? ''} onChange={(event) => updateCell(index, column.key, event.target.value)} onBlur={(event) => void commitCell(index, column.key, event.target.value)} onKeyDown={commitWithEnter} /></td>)}<td className="row-action-cell"><button onClick={() => setRowToDelete(index)} aria-label={`Hapus baris ${index + 1}`}><Trash2 size={12} /></button></td></tr> })}
              {!visibleRows.length && <tr><td className="grid-empty" colSpan={columns.length + 2}>{query ? `Tidak ada data yang cocok dengan “${query}”.` : 'Tabel belum memiliki baris.'}</td></tr>}
            </tbody></table>
          ) : <div className="empty-state">Belum ada tabel. Gunakan tombol Impor baru untuk mengunggah workbook pertama.</div>}
        </div>
        <div className="table-card-footer"><button className="add-row-button" onClick={() => void addRow()} disabled={!detail || busy}>{busy ? <LoaderCircle size={14} className="spin" /> : <CirclePlus size={14} />} Tambah baris</button><span>{detail ? `Menampilkan ${visibleRows.length} dari ${rows.length} baris` : 'Tidak ada data'}</span><div className="table-footer-downloads"><button className="download-csv-button" onClick={() => void downloadActiveTemplate()} disabled={!detail || downloading}><FileSpreadsheet size={13} /> Unduh template</button><button className="download-csv-button" onClick={downloadCSV} disabled={!detail}><ArrowDownToLine size={13} /> Unduh CSV</button></div></div>
        </div>
      </div>

      {notice && <div className="table-notice" role="status"><Check size={14} />{notice}<button onClick={() => setNotice('')} aria-label="Tutup pemberitahuan"><X size={13} /></button></div>}
      <div className="table-quality-note"><span><AlertCircle size={14} /></span><div><strong>Setiap perubahan tercatat di server.</strong><p>Grid ini membaca dan menyimpan data melalui REST API; perpindahan fokus sel otomatis menyimpan nilainya.</p></div><button onClick={openImportNew}>Pelajari impor <ArrowRight size={12} /></button></div>
      <div className="table-page-next"><span><Check size={12} /> Data siap dijadikan bahan publikasi</span><button className="btn-primary" onClick={onNext} disabled={!tables.length}>Lanjut ke Studio AI <ArrowRight size={14} /></button></div>

      {isImportOpen && (
        <div className="modal-backdrop" onMouseDown={(event) => { if (event.target === event.currentTarget) setIsImportOpen(false) }}>
          <section className="modal-card import-modal" role="dialog" aria-modal="true" aria-labelledby="import-title">
            <div className="modal-header">
              <div>
                <span className="eyebrow">{importMode === 'bulk' ? 'UNGGAH TEMPLATE' : importMode === 'single' ? 'PERBARUI TABEL' : 'IMPOR DATA'}</span>
                <h2 className="modal-title" id="import-title">{importMode === 'bulk' ? 'Unggah banyak template sekaligus.' : importMode === 'single' ? 'Unggah template tabel ini.' : 'Bawa tabel Anda ke sini.'}</h2>
                <p className="modal-copy">{importMode === 'bulk' ? 'Satu file Excel boleh berisi banyak sheet. Setiap sheet akan dicocokkan ke tabel yang sesuai.' : importMode === 'single' ? 'File akan menggantikan isi tabel yang sedang dibuka.' : 'Unggah workbook Excel dan tentukan sheet yang ingin disimpan.'}</p>
              </div>
              <button className="modal-close" onClick={() => setIsImportOpen(false)} aria-label="Tutup"><X size={16} /></button>
            </div>
            <div className="modal-body import-modal-body">
              <input ref={fileInputRef} className="visually-hidden" type="file" accept=".xlsx" onChange={handleFileChange} />
              <button className={`excel-file-picker ${workbook ? 'has-file' : ''}`} onClick={() => fileInputRef.current?.click()}>
                <span><FileSpreadsheet size={20} /></span>
                <strong>{workbook ? workbook.name : 'Pilih file Excel (.xlsx)'}</strong>
                <small>{workbook ? `${(workbook.size / 1024 / 1024).toFixed(2)} MB · siap diunggah ke server` : 'Klik untuk memilih workbook dari perangkat'}</small>
                <Upload size={14} />
              </button>
              {importMode === 'single' && importTarget && (
                <div className="import-target-note"><FileSpreadsheet size={14} /><span>Target: <strong>{importTarget.title}</strong></span></div>
              )}
              {importMode === 'bulk' && (
                <>
                  <div className="import-demo-explainer"><span><AlertCircle size={14} /></span><p><strong>Unduh template dulu.</strong> Sheet dari template punya penanda tersembunyi agar langsung memperbarui tabel yang benar. Sheet yang tidak cocok bisa dibuat sebagai tabel baru.</p></div>
                  <label className="import-checkbox"><input type="checkbox" checked={createMissing} onChange={(event) => setCreateMissing(event.target.checked)} /><span>Buat tabel baru untuk sheet yang tidak cocok</span></label>
                </>
              )}
              {importMode !== 'bulk' && (
                <label><span className="field-label">Nama sheet <span>(opsional)</span></span><input className="input-field" value={sheetName} onChange={(event) => setSheetName(event.target.value)} placeholder="Kosongkan untuk memakai sheet pertama" /></label>
              )}
              <div className="import-sheet-preview"><div className="import-sheet-icon"><FileSpreadsheet size={15} /></div><div><strong>{workbook ? workbook.name : 'Belum ada file dipilih'}</strong><small>{workbook ? (importMode === 'bulk' ? 'Semua sheet akan diproses dan dicocokkan' : 'Header baris pertama · tersimpan ke database') : 'Pilih file .xlsx untuk melanjutkan'}</small></div>{workbook && <Check size={14} />}</div>
              <div className="modal-footer">
                <button className="btn-secondary" onClick={() => setIsImportOpen(false)}>Batal</button>
                <button className="btn-primary" onClick={() => void importSheet()} disabled={!workbook || importing}>{importing ? <><LoaderCircle size={14} className="spin" /> Memproses…</> : <>{importMode === 'bulk' ? 'Unggah & cocokkan' : importMode === 'single' ? 'Perbarui tabel' : 'Impor ke server'} <ArrowRight size={14} /></>}</button>
              </div>
            </div>
          </section>
        </div>
      )}
      {rowToDelete !== null && <div className="modal-backdrop" onMouseDown={(event) => { if (event.target === event.currentTarget) setRowToDelete(null) }}><section className="modal-card confirm-delete-modal" role="alertdialog" aria-modal="true" aria-labelledby="delete-row-title"><div className="modal-header"><div><span className="eyebrow">KONFIRMASI</span><h2 className="modal-title" id="delete-row-title">Hapus baris ini?</h2><p className="modal-copy">Baris {rowToDelete + 1} akan dihapus dari database.</p></div><button className="modal-close" onClick={() => setRowToDelete(null)} aria-label="Tutup"><X size={16} /></button></div><div className="modal-body"><div className="modal-footer"><button className="btn-secondary" onClick={() => setRowToDelete(null)}>Batal</button><button className="btn-primary danger-button" onClick={() => void confirmDeleteRow()} disabled={busy}>{busy ? <LoaderCircle size={13} className="spin" /> : <Trash2 size={13} />} Hapus baris</button></div></div></section></div>}
    </section>
  )
}
