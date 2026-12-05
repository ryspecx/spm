const LOWER = 'abcdefghijkmnopqrstuvwxyz'
const UPPER = 'ABCDEFGHJKLMNPQRSTUVWXYZ'
const DIGITS = '23456789'
const SYMBOLS = '!@#$%^&*()-_=+[]{}:,.?'

/** 使用 crypto.getRandomValues 做无偏随机取样。 */
function randomInt(max: number): number {
  const limit = Math.floor(0x100000000 / max) * max
  const buf = new Uint32Array(1)
  do {
    crypto.getRandomValues(buf)
  } while (buf[0] >= limit)
  return buf[0] % max
}

function pick(chars: string): string {
  return chars[randomInt(chars.length)]
}

/** 生成至少包含一类字符的随机口令。 */
export function generatePassword(length = 20): string {
  const pools = [LOWER, UPPER, DIGITS, SYMBOLS]
  const all = pools.join('')
  const chars: string[] = pools.map((pool) => pick(pool))
  while (chars.length < Math.max(length, pools.length)) {
    chars.push(pick(all))
  }
  for (let i = chars.length - 1; i > 0; i -= 1) {
    const j = randomInt(i + 1)
    ;[chars[i], chars[j]] = [chars[j], chars[i]]
  }
  return chars.join('')
}

export type Strength = {
  score: 0 | 1 | 2 | 3 | 4
  label: string
  bits: number
}

/** 用字符集大小 × 长度粗略估算熵值（bit），用于界面提示。 */
export function estimateStrength(password: string): Strength {
  if (!password) {
    return { score: 0, label: '等待输入', bits: 0 }
  }
  let pool = 0
  if (/[a-z]/.test(password)) pool += 26
  if (/[A-Z]/.test(password)) pool += 26
  if (/[0-9]/.test(password)) pool += 10
  if (/[^a-zA-Z0-9]/.test(password)) pool += 24
  const bits = Math.round(password.length * Math.log2(Math.max(pool, 2)))

  if (bits < 40) return { score: 1, label: '偏弱', bits }
  if (bits < 60) return { score: 2, label: '一般', bits }
  if (bits < 80) return { score: 3, label: '较强', bits }
  return { score: 4, label: '很强', bits }
}
