export type Entry = {
  id: string
  title: string
  category: string
  username: string
  password: string
  email: string
  phone: string
  notes: string
  createdAt: string
  updatedAt: string
}

export type EntryInput = Omit<Entry, 'id' | 'createdAt' | 'updatedAt'>

export type Status = {
  initialized: boolean
  unlocked: boolean
  idleSeconds: number
  version: string
}
