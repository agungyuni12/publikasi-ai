import type {
  AIAsset,
  ExportFormat,
  ExportQuality,
  ExportResult,
  ExtraPage,
  ExtractTablesResult,
  ImageTransform,
  PreviewResult,
  Project,
  StudioBab,
  StudioChapter,
  StudioLayout,
  StudioPreview,
  TableDetail,
  TableSummary,
  Template,
  User,
} from '../types'

export class ApiError extends Error {
  status: number
  code: string
  details: string[]

  constructor(status: number, code: string, message: string, details: string[] = []) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.details = details
  }
}

type RequestOptions = Omit<RequestInit, 'body'> & { body?: BodyInit | object }

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const init: RequestInit = {
    credentials: 'include',
    method: options.method ?? 'GET',
    headers: { ...(options.headers ?? {}) },
  }

  if (options.body instanceof FormData) {
    init.body = options.body
  } else if (options.body !== undefined) {
    init.body = JSON.stringify(options.body)
    const headers = new Headers(init.headers)
    if (!headers.has('Content-Type')) headers.set('Content-Type', 'application/json')
    init.headers = headers
  }

  const response = await fetch(path, init)
  if (!response.ok) {
    let payload: { error?: { code?: string; message?: string; details?: string[] } } | null = null
    try {
      payload = await response.json()
    } catch {
      payload = null
    }
    const error = payload?.error
    throw new ApiError(
      response.status,
      error?.code ?? 'REQUEST_FAILED',
      error?.message ?? `Permintaan gagal (${response.status}).`,
      error?.details ?? [],
    )
  }

  if (response.status === 204) return undefined as T
  return (await response.json()) as T
}

async function downloadFile(path: string, fallbackName: string) {
  const response = await fetch(path, { credentials: 'include' })
  if (!response.ok) {
    let payload: { error?: { code?: string; message?: string; details?: string[] } } | null = null
    try {
      payload = await response.json()
    } catch {
      payload = null
    }
    const error = payload?.error
    throw new ApiError(
      response.status,
      error?.code ?? 'DOWNLOAD_FAILED',
      error?.message ?? `Unduhan gagal (${response.status}).`,
      error?.details ?? [],
    )
  }
  const disposition = response.headers.get('Content-Disposition') ?? ''
  const utf8 = /filename\*=UTF-8''([^;]+)/i.exec(disposition)
  const plain = /filename="?([^";]+)"?/i.exec(disposition)
  let name = fallbackName
  if (utf8) {
    try { name = decodeURIComponent(utf8[1]) } catch { name = fallbackName }
  } else if (plain) {
    name = plain[1]
  }
  const blob = await response.blob()
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = name
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  URL.revokeObjectURL(url)
}

export const api = {
  register: (data: { email: string; password: string; name: string }) =>
    request<{ user_id: string; message: string }>('/api/auth/register', { method: 'POST', body: data }),
  login: (data: { email: string; password: string }) =>
    request<{ user_id: string; email: string; name: string }>('/api/auth/login', { method: 'POST', body: data }),
  logout: () => request<{ message: string }>('/api/auth/logout', { method: 'POST', body: {} }),
  me: () => request<User>('/api/auth/me'),

  listProjects: () => request<{ projects: Project[] }>('/api/projects').then((data) => data.projects),
  createProject: (data: { title: string; description: string; category: string }) =>
    request<Project>('/api/projects', { method: 'POST', body: data }),
  getProject: (projectId: string) => request<Project>(`/api/projects/${projectId}`),
  deleteProject: (projectId: string) => request<{ status: string; project_id: string }>(`/api/projects/${projectId}`, { method: 'DELETE' }),

  listTemplates: (projectId: string) =>
    request<{ templates: Template[] }>(`/api/projects/${projectId}/templates`).then((data) => data.templates),
  uploadTemplate: (projectId: string, file: File) => {
    const form = new FormData()
    form.append('file', file)
    return request<Template>(`/api/projects/${projectId}/templates`, { method: 'POST', body: form })
  },
  deleteTemplate: (projectId: string, templateId: string) =>
    request<{ message: string }>(`/api/projects/${projectId}/templates/${templateId}`, { method: 'DELETE' }),
  reorderTemplates: (projectId: string, templateIds: string[]) =>
    request<{ templates: Template[] }>(`/api/projects/${projectId}/templates/reorder`, {
      method: 'POST',
      body: { template_ids: templateIds },
    }).then((data) => data.templates),

  listTables: (projectId: string) =>
    request<{ tables: TableSummary[] }>(`/api/projects/${projectId}/tables`).then((data) => data.tables),
  importTable: (projectId: string, file: File, sheetName: string) => {
    const form = new FormData()
    form.append('file', file)
    if (sheetName.trim()) form.append('sheet_name', sheetName.trim())
    return request<{ table_id: string; title: string; row_count: number; columns: string[] }>(
      `/api/projects/${projectId}/tables/import`,
      { method: 'POST', body: form },
    )
  },
  downloadTableTemplate: (projectId: string, tableId: string) =>
    downloadFile(`/api/projects/${projectId}/tables/${tableId}/template`, 'template-tabel.xlsx'),
  downloadTableTemplates: (projectId: string, tableIds: string[]) =>
    downloadFile(`/api/projects/${projectId}/tables/template?ids=${encodeURIComponent(tableIds.join(','))}`, 'template-tabel.xlsx'),
  importTableInto: (projectId: string, tableId: string, file: File, sheetName = '') => {
    const form = new FormData()
    form.append('file', file)
    if (sheetName.trim()) form.append('sheet_name', sheetName.trim())
    return request<{ table_id: string; title: string; sheet_name: string; row_count: number; columns: string[]; updated: number }>(
      `/api/projects/${projectId}/tables/${tableId}/import`,
      { method: 'POST', body: form },
    )
  },
  importTableTemplates: (projectId: string, file: File, createMissing = false) => {
    const form = new FormData()
    form.append('file', file)
    form.append('create_missing', createMissing ? 'true' : 'false')
    return request<{ updated: number; created: number; skipped: number; messages: string[]; tables: TableSummary[] }>(
      `/api/projects/${projectId}/tables/import-bulk`,
      { method: 'POST', body: form },
    )
  },
  getTable: (projectId: string, tableId: string) =>
    request<TableDetail>(`/api/projects/${projectId}/tables/${tableId}`),
  extractTables: (projectId: string) =>
    request<ExtractTablesResult>(`/api/projects/${projectId}/tables/extract-templates`, { method: 'POST', body: {} }),
  updateCell: (projectId: string, tableId: string, rowIndex: number, columnKey: string, value: string) =>
    request<{ status: string }>(`/api/projects/${projectId}/tables/${tableId}/cell`, {
      method: 'PUT',
      body: { row_index: rowIndex, column_key: columnKey, value },
    }),
  addRow: (projectId: string, tableId: string) =>
    request<{ status: string; row_index: number; row_count: number }>(
      `/api/projects/${projectId}/tables/${tableId}/rows`,
      { method: 'POST', body: {} },
    ),
  deleteRow: (projectId: string, tableId: string, rowIndex: number) =>
    request<{ status: string; row_count: number }>(
      `/api/projects/${projectId}/tables/${tableId}/rows/${rowIndex}`,
      { method: 'DELETE' },
    ),

  listAssets: (projectId: string) =>
    request<{ assets: AIAsset[] }>(`/api/projects/${projectId}/assets`).then((data) => data.assets),

  studioBabs: (projectId: string) =>
    request<{ babs: StudioBab[] }>(`/api/projects/${projectId}/studio`).then((data) => data.babs),
  studioChapter: (projectId: string, templateId: string) =>
    request<StudioChapter>(`/api/projects/${projectId}/studio/${templateId}`),
  saveStudioBlock: (projectId: string, templateId: string, blockKey: string, text: string, autoPaginate = false) =>
    request<{ status: string; edited: boolean; text: string; paginated?: boolean; extra_pages?: number }>(
      `/api/projects/${projectId}/studio/${templateId}/blocks/${encodeURIComponent(blockKey)}`,
      { method: 'PUT', body: { text, auto_paginate: autoPaginate } },
    ),
  resetStudioBlock: (projectId: string, templateId: string, blockKey: string) =>
    request<{ status: string }>(
      `/api/projects/${projectId}/studio/${templateId}/blocks/${encodeURIComponent(blockKey)}`,
      { method: 'DELETE' },
    ),
  generateStudioBlock: (projectId: string, templateId: string, blockKey: string, instruction: string) =>
    request<{ text: string; source: string }>(
      `/api/projects/${projectId}/studio/${templateId}/blocks/${encodeURIComponent(blockKey)}/ai`,
      { method: 'POST', body: { instruction } },
    ),
  studioChapterPreview: (projectId: string, templateId: string, refresh = false) =>
    request<StudioPreview>(`/api/projects/${projectId}/studio/${templateId}/preview${refresh ? '?refresh=1' : ''}`),
  studioChapterLayout: (projectId: string, templateId: string, refresh = false) =>
    request<{ preview: StudioPreview; layout: StudioLayout }>(`/api/projects/${projectId}/studio/${templateId}/layout${refresh ? '?refresh=1' : ''}`),
  createExtraPage: (projectId: string, templateId: string, data: { title: string; side: 'left' | 'right'; content: string; after_page: number }) =>
    request<ExtraPage>(`/api/projects/${projectId}/studio/${templateId}/extra-pages`, { method: 'POST', body: data }),
  updateExtraPage: (projectId: string, templateId: string, extraId: string, data: { title: string; side: 'left' | 'right'; content: string; after_page: number }) =>
    request<ExtraPage>(`/api/projects/${projectId}/studio/${templateId}/extra-pages/${extraId}`, { method: 'PUT', body: data }),
  deleteExtraPage: (projectId: string, templateId: string, extraId: string) =>
    request<{ status: string }>(`/api/projects/${projectId}/studio/${templateId}/extra-pages/${extraId}`, { method: 'DELETE' }),
  deleteTemplatePage: (projectId: string, templateId: string, pageIndex: number) =>
    request<{ status: string; page_index: number }>(`/api/projects/${projectId}/studio/${templateId}/pages/${pageIndex}/delete`, { method: 'POST', body: {} }),
  restoreTemplatePage: (projectId: string, templateId: string, pageIndex: number) =>
    request<{ status: string; page_index: number }>(`/api/projects/${projectId}/studio/${templateId}/pages/${pageIndex}/delete`, { method: 'DELETE' }),
  duplicateTemplatePage: (projectId: string, templateId: string, pageIndex: number) =>
    request<{ status: string; page_index: number }>(`/api/projects/${projectId}/studio/${templateId}/pages/${pageIndex}/duplicate`, { method: 'POST', body: {} }),
  undoTemplateDuplicate: (projectId: string, templateId: string, pageIndex: number) =>
    request<{ status: string; page_index: number }>(`/api/projects/${projectId}/studio/${templateId}/pages/${pageIndex}/duplicate`, { method: 'DELETE' }),
  uploadStudioImage: (projectId: string, templateId: string, imageKey: string, file: File, transform?: ImageTransform) => {
    const form = new FormData()
    form.append('file', file)
    if (transform) {
      form.append('scale', String(transform.scale))
      form.append('offset_x', String(transform.offset_x))
      form.append('offset_y', String(transform.offset_y))
    }
    return request<{ status: string; image_key: string; source: string; source_url?: string }>(
      `/api/projects/${projectId}/studio/${templateId}/images/${encodeURIComponent(imageKey)}`,
      { method: 'POST', body: form },
    )
  },
  setStudioImageAsset: (projectId: string, templateId: string, imageKey: string, assetId: string, transform?: ImageTransform) =>
    request<{ status: string; image_key: string; source: string; source_url?: string }>(
      `/api/projects/${projectId}/studio/${templateId}/images/${encodeURIComponent(imageKey)}`,
      { method: 'POST', body: { asset_id: assetId, ...(transform ?? {}) } },
    ),
  updateStudioImageTransform: (projectId: string, templateId: string, imageKey: string, transform: ImageTransform) =>
    request<{ status: string; scale: number; offset_x: number; offset_y: number }>(
      `/api/projects/${projectId}/studio/${templateId}/images/${encodeURIComponent(imageKey)}`,
      { method: 'PUT', body: transform },
    ),
  resetStudioImage: (projectId: string, templateId: string, imageKey: string) =>
    request<{ status: string }>(
      `/api/projects/${projectId}/studio/${templateId}/images/${encodeURIComponent(imageKey)}`,
      { method: 'DELETE' },
    ),
  generateImage: (projectId: string, data: { prompt: string; type: 'cover' | 'divider'; aspect_ratio: string }) =>
    request<AIAsset>(`/api/projects/${projectId}/ai/generate-image`, { method: 'POST', body: data }),
  generateSummary: (projectId: string, data: { table_id: string; instructions: string }) =>
    request<{ summary_text: string; asset_id: string; table_id: string }>(
      `/api/projects/${projectId}/ai/generate-summary`,
      { method: 'POST', body: data },
    ),
  createChart: (
    projectId: string,
    data: { table_id: string; chart_type: 'bar' | 'line' | 'pie'; x_column: string; y_column: string },
  ) =>
    request<{ chart_id: string; svg_content: string; chart_type: string; table_id: string }>(
      `/api/projects/${projectId}/charts`,
      { method: 'POST', body: data },
    ),

  preview: (projectId: string, refresh = false) => request<PreviewResult>(`/api/projects/${projectId}/preview${refresh ? '?refresh=1' : ''}`),
  exportProject: (projectId: string, data: { export_format: ExportFormat; quality: ExportQuality }) =>
    request<ExportResult>(`/api/projects/${projectId}/export`, { method: 'POST', body: data }),
}

export type { ExportFormat, ExportQuality }
