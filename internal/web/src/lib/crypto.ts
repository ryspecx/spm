// 传输加密：RSA-4096 + AES-256-GCM 混合加密。
//   - 创建/解锁/刷新会话时，前端生成一次性 AES 密钥加密载荷，再用服务端 RSA
//     公钥包装该密钥（bootstrap），同时把新协商的会话密钥放入明文交给服务端。
//   - 解锁后，请求与响应中的敏感字段都用会话 AES 密钥加密，服务端不再看到明文。
// 说明：http://127.0.0.1 属于浏览器安全上下文，crypto.subtle 可用，因此无需
// HTTPS 证书即可使用 Web Crypto；私钥仅驻留服务端内存，重启即轮换。

const subtle = globalThis.crypto?.subtle
if (!subtle) {
  throw new Error('当前环境不支持 Web Crypto，请使用 https 或 http://127.0.0.1 访问')
}

function bytesToBase64(bytes: Uint8Array): string {
  let bin = ''
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i])
  return btoa(bin)
}

function base64ToBytes(s: string): Uint8Array {
  const bin = atob(s)
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}

export type Envelope = { k?: string; iv: string; data: string }

let cachedPubKey: CryptoKey | null = null
let sessionKey: Uint8Array | null = null

export function invalidatePublicKey(): void {
  cachedPubKey = null
}

export function clearSessionKey(): void {
  sessionKey = null
}

export function hasSessionKey(): boolean {
  return sessionKey !== null
}

export function setSessionKey(key: Uint8Array): void {
  sessionKey = key
}

export function generateSessionKey(): Uint8Array {
  return crypto.getRandomValues(new Uint8Array(32))
}

export function sessionKeyToBase64(key: Uint8Array): string {
  return bytesToBase64(key)
}

async function getPublicKey(): Promise<CryptoKey> {
  if (cachedPubKey) return cachedPubKey
  const res = await fetch('/api/crypto/public-key', { credentials: 'same-origin' })
  if (!res.ok) throw new Error('获取公钥失败')
  const jwk = (await res.json()) as JsonWebKey
  cachedPubKey = await subtle.importKey('jwk', jwk, { name: 'RSA-OAEP', hash: 'SHA-256' }, false, [
    'encrypt',
  ])
  return cachedPubKey
}

async function importAesKey(raw: Uint8Array, usage: KeyUsage[]): Promise<CryptoKey> {
  return subtle.importKey('raw', raw as unknown as BufferSource, { name: 'AES-GCM' }, false, usage)
}

async function aesEncrypt(rawKey: Uint8Array, plaintext: Uint8Array): Promise<{ iv: string; data: string }> {
  const key = await importAesKey(rawKey, ['encrypt'])
  const iv = crypto.getRandomValues(new Uint8Array(12))
  const ct = await subtle.encrypt({ name: 'AES-GCM', iv }, key, plaintext as unknown as BufferSource)
  return { iv: bytesToBase64(iv), data: bytesToBase64(new Uint8Array(ct)) }
}

async function aesDecrypt(rawKey: Uint8Array, env: { iv: string; data: string }): Promise<Uint8Array> {
  const key = await importAesKey(rawKey, ['decrypt'])
  const pt = await subtle.decrypt(
    { name: 'AES-GCM', iv: base64ToBytes(env.iv) as unknown as BufferSource },
    key,
    base64ToBytes(env.data) as unknown as BufferSource,
  )
  return new Uint8Array(pt)
}

// bootstrap 信封：用 RSA 公钥包装一次性 AES 密钥，再用该密钥加密明文。
export async function encryptBootstrap(plainObj: unknown): Promise<Envelope> {
  const pub = await getPublicKey()
  const aesKey = crypto.getRandomValues(new Uint8Array(32))
  const { iv, data } = await aesEncrypt(aesKey, new TextEncoder().encode(JSON.stringify(plainObj)))
  const wrapped = await subtle.encrypt({ name: 'RSA-OAEP' }, pub, aesKey)
  return { k: bytesToBase64(new Uint8Array(wrapped)), iv, data }
}

// 会话信封：用已协商的会话 AES 密钥加密明文。
export async function encryptSession(plainObj: unknown): Promise<Envelope> {
  if (!sessionKey) throw new Error('会话密钥未就绪')
  const { iv, data } = await aesEncrypt(sessionKey, new TextEncoder().encode(JSON.stringify(plainObj)))
  return { iv, data }
}

// 解密会话信封（用于按需拉取的口令等响应）。
export async function decryptSession(env: Envelope): Promise<string> {
  if (!sessionKey) throw new Error('会话密钥未就绪')
  const pt = await aesDecrypt(sessionKey, env)
  return new TextDecoder().decode(pt)
}
