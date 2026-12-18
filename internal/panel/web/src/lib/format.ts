import type { CacheStats } from './types'

const number = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 4 })
const short = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 2 })
const dateTime = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'short', timeStyle: 'medium', hour12: false })
const clock = new Intl.DateTimeFormat('zh-CN', { timeStyle: 'medium', hour12: false })

export const fmt = (n?: number) => n != null && Number.isFinite(Number(n)) ? number.format(n) : '—'
export const compact = (n?: number) => n != null && n >= 10000 ? short.format(n) : fmt(n)
export const percent = (part: number, total: number) => total > 0 ? `${Number((part / total * 100).toFixed(1))}%` : '—'
export const cacheRate = ({cache_hit_tokens = 0, cache_miss_tokens = 0}: CacheStats) => percent(cache_hit_tokens, cache_hit_tokens + cache_miss_tokens)
export const latency = (n?: number) => !n ? '—' : n < 1000 ? `${Math.round(n)} ms` : `${(n/1000).toFixed(2)} s`
export const region = (realm?: string) => realm === 'global' ? '国际版' : '国内版'
export const timestamp = (iso?: string) => !iso || iso.startsWith('0001-') ? 0 : Date.parse(iso) || 0
export function dateLabel(iso?: string, mode: 'full' | 'time' = 'full') {
  const time = timestamp(iso)
  return time ? (mode === 'time' ? clock : dateTime).format(time) : '—'
}
export function duration(seconds: number) {
  if (seconds <= 0) return '—'
  if (seconds < 60) return `${Math.ceil(seconds)} 秒`
  if (seconds < 3600) return `${Math.floor(seconds / 60)} 分 ${Math.floor(seconds % 60)} 秒`
  if (seconds < 86400) return `${Math.floor(seconds / 3600)} 小时 ${Math.floor(seconds / 60 % 60)} 分`
  return `${Math.floor(seconds / 86400)} 天 ${Math.floor(seconds / 3600 % 24)} 小时`
}

export function matches(text: string, query: string) {
  const normalized = text.toLowerCase()
  return query.trim().toLowerCase().split(/\s+/).every(word => normalized.includes(word))
}
