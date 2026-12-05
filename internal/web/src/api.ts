import type { Entry, EntryInput, Status } from './types'
import * as crypto from './lib/crypto'
import type { Envelope } from './lib/crypto'

const ENC_CT = 'application/vnd.spm.enc+json'

// 会话级按需字段缓存：同一解锁会话内已拉取的备注/口令不再重复请求；
// 锁定、会话失效（401）、条目更新或删除时失效，避免返回旧数据。
const notesCache = new Map<string, Promise<string>>()
const passwordCache = new Map<string, Promise<string>>()

function cachedFetch(
  cache: Map<string, Promise<string>>,
  id: string,
  loader: () => Promise<string>,
): Promise<string> {
  const hit = cache.get(id)
  if (hit) return hit
  const pending = loader().catch((err) => {
    cache.delete(id) // 失败不缓存，允许后续重试
    throw err
  })
  cache.set(id, pending)
  return pending
}

// 不传 id 时清空全部缓存（锁定/会话失效）；传 id 时只失效单条（更新/删除）。
export function clearOnDemandCache(id?: string): void {
  if (id === undefined) {
    notesCache.clear()
    passwordCache.clear()
  } else {
    notesCache.delete(id)
    passwordCache.delete(id)
  }
}

export class ApiError extends Error {
  status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

async function handleResponse<T>(res: Response, text?: string): Promise<T> {
  const body = text ?? (await res.text())
  let data: unknown
  if (body) {
    try {
      data = JSON.parse(body)
    } catch {
      data = undefined
    }
  }
  if (!res.ok) {
    if (res.status === 401) {
      crypto.clearSessionKey()
      clearOnDemandCache()
    }
    const message = (data as { error?: string } | undefined)?.error ?? `请求失败（${res.status}）`
    throw new ApiError(res.status, message)
  }
  return data as T
}

// 普通请求：列表、分类、状态、锁定、删除等不含敏感字段的接口。
async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body !== undefined) {
    headers.set('Content-Type', 'application/json')
  }
  const res = await fetch(path, { ...init, headers, credentials: 'same-origin' })
  return handleResponse<T>(res)
}

// bootstrap：主密码与会话密钥用 RSA 公钥加密后传输（创建/解锁/刷新会话）。
async function sendBootstrap<T>(path: string, obj: unknown): Promise<T> {
  const send = () =>
    crypto.encryptBootstrap(obj).then((env) =>
      fetch(path, {
        method: 'POST',
        headers: { 'Content-Type': ENC_CT },
        body: JSON.stringify(env),
        credentials: 'same-origin',
      }),
    )
  let res = await send()
  if (!res.ok) {
    const text = await res.text()
    if (res.status === 400 && /解密/.test(text)) {
      crypto.invalidatePublicKey()
      res = await send()
    } else {
      return handleResponse<T>(res, text)
    }
  }
  return handleResponse<T>(res)
}

// 页面刷新后会话 Cookie 仍在，但内存里的会话密钥已丢失，重新协商一份。
async function ensureSessionKey(): Promise<void> {
  if (crypto.hasSessionKey()) return
  const key = crypto.generateSessionKey()
  await sendBootstrap<{ ok: boolean }>('/api/session/key', {
    sessionKey: crypto.sessionKeyToBase64(key),
  })
  crypto.setSessionKey(key)
}

// 会话期请求：条目录入、改密等用会话 AES 密钥加密。
async function sendSession<T>(path: string, method: string, obj: unknown): Promise<T> {
  await ensureSessionKey()
  const send = () =>
    crypto.encryptSession(obj).then((env) =>
      fetch(path, {
        method,
        headers: { 'Content-Type': ENC_CT },
        body: JSON.stringify(env),
        credentials: 'same-origin',
      }),
    )
  let res = await send()
  if (!res.ok) {
    const text = await res.text()
    if (res.status === 400 && /解密/.test(text)) {
      crypto.clearSessionKey()
      await ensureSessionKey()
      res = await send()
    } else {
      return handleResponse<T>(res, text)
    }
  }
  return handleResponse<T>(res)
}

export const api = {
  status: () => request<Status>('/api/status'),

  createVault: async (password: string): Promise<{ unlocked: boolean }> => {
    const key = crypto.generateSessionKey()
    const result = await sendBootstrap<{ unlocked: boolean }>('/api/vault/create', {
      password,
      sessionKey: crypto.sessionKeyToBase64(key),
    })
    crypto.setSessionKey(key)
    return result
  },

  unlock: async (password: string): Promise<{ unlocked: boolean }> => {
    const key = crypto.generateSessionKey()
    const result = await sendBootstrap<{ unlocked: boolean }>('/api/vault/unlock', {
      password,
      sessionKey: crypto.sessionKeyToBase64(key),
    })
    crypto.setSessionKey(key)
    return result
  },

  lock: () => {
    crypto.clearSessionKey()
    clearOnDemandCache()
    return request<{ unlocked: boolean }>('/api/vault/lock', { method: 'POST' })
  },

  fetchSettings: () =>
    request<{ port: number; clipboard_clear_seconds: number }>('/api/settings'),

  updatePort: (port: number) =>
    request<{ restartRequired: boolean }>('/api/settings/port', {
      method: 'PUT',
      body: JSON.stringify({ port }),
    }),

  updateClipboardClear: (seconds: number) =>
    request<{ saved: boolean }>('/api/settings/clipboard-clear', {
      method: 'PUT',
      body: JSON.stringify({ clipboard_clear_seconds: seconds }),
    }),

  changePassword: (current: string, next: string) =>
    sendSession<{ changed: boolean }>('/api/vault/password', 'POST', {
      currentPassword: current,
      newPassword: next,
    }),

  list: async (): Promise<Entry[]> => {
    const data = await request<{ entries: Entry[] | null }>('/api/entries')
    return data.entries ?? []
  },

  create: (input: EntryInput) => sendSession<Entry>('/api/entries', 'POST', input),

  update: async (id: string, input: EntryInput) => {
    const entry = await sendSession<Entry>(`/api/entries/${encodeURIComponent(id)}`, 'PUT', input)
    clearOnDemandCache(id) // 保存后失效缓存，确保下次拉取最新值
    return entry
  },

  remove: async (id: string) => {
    await request<void>(`/api/entries/${encodeURIComponent(id)}`, { method: 'DELETE' })
    clearOnDemandCache(id)
  },

  fetchPassword: (id: string): Promise<string> =>
    cachedFetch(passwordCache, id, async () => {
      await ensureSessionKey()
      const env = await request<Envelope>(`/api/entries/${encodeURIComponent(id)}/password`)
      const json = await crypto.decryptSession(env)
      return (JSON.parse(json) as { password: string }).password
    }),

  fetchNotes: (id: string): Promise<string> =>
    cachedFetch(notesCache, id, async () => {
      await ensureSessionKey()
      const env = await request<Envelope>(`/api/entries/${encodeURIComponent(id)}/notes`)
      const json = await crypto.decryptSession(env)
      return (JSON.parse(json) as { notes: string }).notes
    }),

  categories: async (): Promise<string[]> => {
    const data = await request<{ categories: string[] | null }>('/api/categories')
    return data.categories ?? []
  },

  addCategory: async (name: string): Promise<string[]> => {
    const data = await request<{ categories: string[] | null }>('/api/categories', {
      method: 'POST',
      body: JSON.stringify({ name }),
    })
    return data.categories ?? []
  },

  renameCategory: async (from: string, to: string): Promise<string[]> => {
    const data = await request<{ categories: string[] | null }>(
      `/api/categories/${encodeURIComponent(from)}`,
      { method: 'PUT', body: JSON.stringify({ name: to }) },
    )
    return data.categories ?? []
  },

  deleteCategory: async (name: string): Promise<string[]> => {
    const data = await request<{ categories: string[] | null }>(
      `/api/categories/${encodeURIComponent(name)}`,
      { method: 'DELETE' },
    )
    return data.categories ?? []
  },
}
