// 与后端交互的数据结构定义。

export interface Settings {
  idle_timeout_seconds: number
  clip_timeout_seconds: number
  cache_expire_seconds: number
  auto_hide_seconds: number
  font_size: 'small' | 'normal' | 'medium' | 'large'
}

export interface EntryView {
  id: string
  title: string
  category: string
  account: string
  bind_email: string
  bind_phone: string
  has_note: boolean
  created_at: string
  updated_at: string
}

export interface Snapshot {
  version: string
  uncategory: string
  categories: string[]
  category_colors: Record<string, string>
  settings: Settings
  entries: EntryView[]
}

export interface Status {
  initialized: boolean
  unlocked: boolean
  idle_remaining_seconds: number
  version: string
  author: string
  repo: string
}

export interface Heartbeat {
  unlocked: boolean
  idle_remaining_seconds: number
}

export interface EntryInput {
  id?: string
  title: string
  category: string
  account: string
  password: string
  bind_email: string
  bind_phone: string
  note: string
}

export interface CreateEntryResult {
  entry: EntryView
  snapshot: Snapshot
}

export interface BackupResult {
  filename: string
  size: number
  hash: string
}

export type SecretField = 'password' | 'note'
