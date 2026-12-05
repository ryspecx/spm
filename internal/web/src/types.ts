// 列表与写回响应中的条目元数据，不含口令与备注（二者均按需拉取）。
export type Entry = {
  id: string
  title: string
  category: string
  username: string
  email: string
  phone: string
  createdAt: string
  updatedAt: string
}

// 新增/编辑时提交的完整字段，包含口令与备注。
export type EntryInput = {
  title: string
  category: string
  username: string
  email: string
  phone: string
  notes: string
  password: string
}

export type Status = {
  initialized: boolean
  unlocked: boolean
  idleSeconds: number
  version: string
}
