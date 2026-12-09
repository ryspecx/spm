// 与后端的安全通信客户端：RSA4096 握手 + AES-256-GCM 报文加密。

import type {
  BackupResult,
  CreateEntryResult,
  EntryInput,
  Heartbeat,
  SecretField,
  Settings,
  Snapshot,
  Status,
} from '../types'

/** 业务错误，code 对应后端错误码。 */
export class ApiError extends Error {
  code: string

  constructor(message: string, code = 'error') {
    super(message)
    this.name = 'ApiError'
    this.code = code
  }
}

/** 通信会话失效错误，内部用于自动重新握手。 */
class SessionError extends Error {}

const textEncoder = new TextEncoder()
const textDecoder = new TextDecoder()

/** 将二进制数据编码为 Base64。 */
function toBase64(input: ArrayBuffer | Uint8Array): string {
  const bytes = input instanceof Uint8Array ? input : new Uint8Array(input)
  let binary = ''
  const chunk = 0x8000
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk))
  }
  return btoa(binary)
}

/** 将 Base64 解码为字节数组。 */
function fromBase64(value: string): Uint8Array<ArrayBuffer> {
  const binary = atob(value)
  const bytes = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i += 1) {
    bytes[i] = binary.charCodeAt(i)
  }
  return bytes
}

/** 将 PEM 公钥导入为 WebCrypto RSA-OAEP 密钥。 */
async function importPublicKey(pem: string): Promise<CryptoKey> {
  const body = pem
    .replace(/-----BEGIN PUBLIC KEY-----/, '')
    .replace(/-----END PUBLIC KEY-----/, '')
    .replace(/\s+/g, '')
  return crypto.subtle.importKey(
    'spki',
    fromBase64(body),
    { name: 'RSA-OAEP', hash: 'SHA-256' },
    false,
    ['encrypt'],
  )
}

/** 安全通信客户端。 */
export class SecureClient {
  private sessionId = ''
  private aesKey: CryptoKey | null = null
  private connecting: Promise<void> | null = null

  /** 建立通信会话：获取公钥、上报 AES 密钥。 */
  async connect(): Promise<void> {
    if (this.connecting) {
      return this.connecting
    }
    this.connecting = this.doConnect()
    try {
      await this.connecting
    } finally {
      this.connecting = null
    }
  }

  private async doConnect(): Promise<void> {
    const pubRes = await fetch('/api/handshake/pubkey', { cache: 'no-store' })
    if (!pubRes.ok) {
      throw new ApiError('无法获取服务器公钥', 'network')
    }
    const pubJson = (await pubRes.json()) as { public_key?: string }
    if (!pubJson.public_key) {
      throw new ApiError('服务器公钥格式异常', 'network')
    }
    const rsaKey = await importPublicKey(pubJson.public_key)
    const aesKey = await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, true, [
      'encrypt',
      'decrypt',
    ])
    const rawKey = await crypto.subtle.exportKey('raw', aesKey)
    const wrapped = await crypto.subtle.encrypt({ name: 'RSA-OAEP' }, rsaKey, rawKey)
    const hsRes = await fetch('/api/handshake', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ key: toBase64(wrapped) }),
      cache: 'no-store',
    })
    const hsJson = (await hsRes.json()) as { session_id?: string; error?: string }
    if (!hsRes.ok || !hsJson.session_id) {
      throw new ApiError(hsJson.error ?? '通信握手失败', 'network')
    }
    this.aesKey = aesKey
    this.sessionId = hsJson.session_id
  }

  /** 调用加密接口，会话失效时自动重新握手并重试一次。 */
  async call<T>(path: string, payload: unknown = {}): Promise<T> {
    try {
      return await this.request<T>(path, payload)
    } catch (error) {
      if (error instanceof SessionError) {
        this.sessionId = ''
        this.aesKey = null
        await this.connect()
        return this.request<T>(path, payload)
      }
      throw error
    }
  }

  private async request<T>(path: string, payload: unknown): Promise<T> {
    if (!this.aesKey || !this.sessionId) {
      await this.connect()
    }
    const key = this.aesKey
    if (!key) {
      throw new ApiError('通信密钥未建立', 'network')
    }
    const iv = crypto.getRandomValues(new Uint8Array(12))
    const encrypted = await crypto.subtle.encrypt(
      { name: 'AES-GCM', iv },
      key,
      textEncoder.encode(JSON.stringify(payload)),
    )
    const res = await fetch(path, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-SPM-Session': this.sessionId,
      },
      body: JSON.stringify({ n: toBase64(iv), d: toBase64(encrypted) }),
      cache: 'no-store',
    })
    const body = (await res.json()) as {
      n?: string
      d?: string
      error?: string
      ok?: boolean
      data?: T
      code?: string
    }
    if (res.status === 401) {
      throw new SessionError(body.error ?? '会话已失效')
    }
    if (!body.n || !body.d) {
      throw new ApiError(body.error ?? '服务器响应异常', body.code ?? 'network')
    }
    const plain = await crypto.subtle.decrypt(
      { name: 'AES-GCM', iv: fromBase64(body.n) },
      key,
      fromBase64(body.d),
    )
    const message = JSON.parse(textDecoder.decode(plain)) as {
      ok: boolean
      data?: T
      error?: string
      code?: string
    }
    if (!message.ok) {
      throw new ApiError(message.error ?? '操作失败', message.code ?? 'error')
    }
    return message.data as T
  }

  status(): Promise<Status> {
    return this.call<Status>('/api/status')
  }

  heartbeat(active: boolean): Promise<Heartbeat> {
    return this.call<Heartbeat>('/api/vault/heartbeat', { active })
  }

  init(passphrase: string): Promise<Snapshot> {
    return this.call<Snapshot>('/api/vault/init', { passphrase })
  }

  unlock(passphrase: string): Promise<Snapshot> {
    return this.call<Snapshot>('/api/vault/unlock', { passphrase })
  }

  lock(): Promise<{ locked: boolean }> {
    return this.call<{ locked: boolean }>('/api/vault/lock')
  }

  snapshot(): Promise<Snapshot> {
    return this.call<Snapshot>('/api/vault/snapshot')
  }

  createEntry(entry: EntryInput): Promise<CreateEntryResult> {
    return this.call<CreateEntryResult>('/api/entries/create', entry)
  }

  updateEntry(entry: EntryInput): Promise<CreateEntryResult> {
    return this.call<CreateEntryResult>('/api/entries/update', entry)
  }

  deleteEntry(id: string): Promise<Snapshot> {
    return this.call<Snapshot>('/api/entries/delete', { id })
  }

  reveal(id: string, field: SecretField): Promise<{ value: string }> {
    return this.call<{ value: string }>('/api/entries/reveal', { id, field })
  }

  hide(id: string, field: SecretField): Promise<{ hidden: boolean }> {
    return this.call<{ hidden: boolean }>('/api/entries/hide', { id, field })
  }

  addCategory(name: string): Promise<Snapshot> {
    return this.call<Snapshot>('/api/categories/add', { name })
  }

  deleteCategory(name: string): Promise<Snapshot> {
    return this.call<Snapshot>('/api/categories/delete', { name })
  }

  reorderCategories(order: string[]): Promise<Snapshot> {
    return this.call<Snapshot>('/api/categories/reorder', { order })
  }

  setCategoryColor(name: string, color: string): Promise<Snapshot> {
    return this.call<Snapshot>('/api/categories/color', { name, color })
  }

  updateSettings(settings: Settings): Promise<Snapshot> {
    return this.call<Snapshot>('/api/settings/update', settings)
  }

  backupVault(): Promise<BackupResult> {
    return this.call<BackupResult>('/api/vault/backup')
  }
}

/** 全局安全通信客户端。 */
export const client = new SecureClient()
