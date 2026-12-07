export type Tone = 'terracotta' | 'sage' | 'gold' | 'blue'

export type User = {
  user_id: string
  email: string
  name: string
  created_at?: string
}

export type Project = {
  id: string
  user_id?: string
  title: string
  description: string
  category: string
  created_at: string
  updated_at: string
  template_count: number
  table_count: number
  asset_count: number
}

export type Template = {
  id: string
  project_id: string
  file_name: string
  file_path: string
  file_type: string
  file_size: number
  sort_order: number
  created_at?: string
}

export type ColumnDef = {
  key: string
  label: string
}

export type TableSummary = {
  table_id: string
  title: string
  row_count: number
  columns: string[]
  source_template_id?: string
  source_label?: string
  created_at?: string
}

export type ExtractTablesResult = {
  created: number
  removed: number
  skipped: number
  messages: string[]
  tables: TableSummary[]
}

export type StudioBab = {
  template_id: string
  file_name: string
  file_type: string
  sort_order: number
  table_count: number
}

export type StudioBlock = {
  block_key: string
  story_id: string
  index: number
  text: string
  original_text: string
  edited: boolean
}

export type StudioPreview = {
  pdf_url?: string
  total_pages?: number
  warnings?: string[]
}

export type StudioPage = {
  index: number
  image_url: string
  width: number
  height: number
}

export type StudioLine = {
  block_key: string
  page: number
  x: number
  y: number
  w: number
  h: number
  text: string
}

export type StudioLayout = {
  pages: StudioPage[]
  lines: StudioLine[]
}

export type ImageTransform = {
  scale: number
  offset_x: number
  offset_y: number
}

export type StudioImageSlot = {
  image_key: string
  name: string
  kind?: string
  page?: number
  overridden: boolean
  source?: string
  has_source?: boolean
  source_url?: string
  preview_url?: string
  width?: number
  height?: number
  scale?: number
  offset_x?: number
  offset_y?: number
}

export type ExtraPage = {
  extra_id: string
  project_id?: string
  template_id?: string
  title: string
  side: 'left' | 'right'
  content: string
  after_page?: number
  sort_order?: number
  created_at?: string
  updated_at?: string
}

export type PageManager = {
  page_count: number
  deleted_pages: number[]
  duplicates: { duplicate_id: string; source_page: number; after_page: number }[]
}

export type StudioChapter = {
  template: {
    template_id: string
    file_name: string
    file_type: string
    sort_order: number
  }
  blocks: StudioBlock[]
  tables: TableSummary[]
  images?: StudioImageSlot[]
  extra_pages?: ExtraPage[]
  page_manager?: PageManager
  preview: StudioPreview
  layout?: StudioLayout
}

export type TableDetail = {
  table_id: string
  title: string
  headers: string[]
  rows: string[][]
  columns: string[]
  column_defs: ColumnDef[]
  row_count: number
}

export type AIAssetType = 'cover' | 'divider' | 'summary' | 'chart'

export type AIAsset = {
  asset_id: string
  asset_type: AIAssetType
  image_url?: string
  summary_text?: string
  svg_content?: string
  chart_type?: string
  table_id?: string
  created_at?: string
}

export type PreviewResult = {
  mode?: 'html' | 'pdf'
  html_content?: string
  pdf_url?: string
  total_pages: number
  warnings?: string[]
  project?: { id: string; title: string }
}

export type ExportFormat = 'pdf' | 'docx' | 'zip'
export type ExportQuality = 'high' | 'draft'

export type ExportResult = {
  export_id: string
  download_url: string
  status: string
  export_format: string
  quality: string
}
