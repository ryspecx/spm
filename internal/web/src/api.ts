import type { Entry, EntryInput, Status } from './types'

export class ApiError extends Error {
  status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body !== undefined) {
    headers.set('Content-Type', 'application/json')
  }
  const res = await fetch(path, { ...init, headers, credentials: 'same-origin' })

  const text = await res.text()
  let data: unknown
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = undefined
    }
  }

  if (!res.ok) {
    const payload = data as { error?: string } | undefined
    throw new ApiError(res.status, payload?.error ?? `请求失败（${res.status}）`)
  }
  return data as T
}

export const api = {
  status: () => request<Status>('/api/status'),

  createVault: (password: string) =>
    request<{ unlocked: boolean }>('/api/vault/create', {
      method: 'POST',
      body: JSON.stringify({ password }),
    }),

  unlock: (password: string) =>
    request<{ unlocked: boolean }>('/api/vault/unlock', {
      method: 'POST',
      body: JSON.stringify({ password }),
    }),

  lock: () =>
    request<{ unlocked: boolean }>('/api/vault/lock', { method: 'POST' }),

  changePassword: (current: string, next: string) =>
    request<{ changed: boolean }>('/api/vault/password', {
      method: 'POST',
      body: JSON.stringify({ currentPassword: current, newPassword: next }),
    }),

  list: async () => {
    const data = await request<{ entries: Entry[] | null }>('/api/entries')
    return data.entries ?? []
  },

  create: (input: EntryInput) =>
    request<Entry>('/api/entries', {
      method: 'POST',
      body: JSON.stringify(input),
    }),

  update: (id: string, input: EntryInput) =>
    request<Entry>(`/api/entries/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(input),
    }),

  remove: (id: string) =>
    request<void>(`/api/entries/${encodeURIComponent(id)}`, { method: 'DELETE' }),

  categories: async () => {
    const data = await request<{ categories: string[] | null }>('/api/categories')
    return data.categories ?? []
  },

  addCategory: async (name: string) => {
    const data = await request<{ categories: string[] | null }>('/api/categories', {
      method: 'POST',
      body: JSON.stringify({ name }),
    })
    return data.categories ?? []
  },

  renameCategory: async (from: string, to: string) => {
    const data = await request<{ categories: string[] | null }>(
      `/api/categories/${encodeURIComponent(from)}`,
      { method: 'PUT', body: JSON.stringify({ name: to }) },
    )
    return data.categories ?? []
  },

  deleteCategory: async (name: string) => {
    const data = await request<{ categories: string[] | null }>(
      `/api/categories/${encodeURIComponent(name)}`,
      { method: 'DELETE' },
    )
    return data.categories ?? []
  },
}
