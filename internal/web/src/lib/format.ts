const PALETTE = ['#d3f45a', '#6fd3c7', '#ffb454', '#8ab4ff', '#e0a3ff', '#ff8f9c', '#9ee7a2']

/** 由分类名稳定地映射到一个强调色，便于列表快速识别。 */
export function categoryColor(name: string): string {
  let hash = 0
  for (const ch of name) {
    hash = (hash * 31 + (ch.codePointAt(0) ?? 0)) % 9973
  }
  return PALETTE[hash % PALETTE.length]
}

export function formatDateTime(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return '—'
  return date.toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function formatClock(totalSeconds: number): string {
  const safe = Math.max(0, Math.floor(totalSeconds))
  const minutes = Math.floor(safe / 60)
  const seconds = safe % 60
  return `${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}`
}
