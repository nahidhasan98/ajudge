import type { Contest, Verdict } from './types'

const rtf = new Intl.RelativeTimeFormat('en', { numeric: 'auto' })

export function timeAgo(iso: string, now = Date.now()): string {
  const s = Math.round((new Date(iso).getTime() - now) / 1000)
  const a = Math.abs(s)
  if (a < 45) return 'just now'
  if (a < 3600) return rtf.format(Math.round(s / 60), 'minute')
  if (a < 86400) return rtf.format(Math.round(s / 3600), 'hour')
  if (a < 30 * 86400) return rtf.format(Math.round(s / 86400), 'day')
  return dateTime(iso)
}

const dtf = new Intl.DateTimeFormat(undefined, {
  year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit',
})
export function dateTime(iso: string): string {
  return dtf.format(new Date(iso))
}

/** 150 → "2h 30m". */
export function minutes(m: number): string {
  const d = Math.floor(m / 1440)
  const h = Math.floor((m % 1440) / 60)
  const mm = m % 60
  return [d && `${d}d`, h && `${h}h`, (mm || (!d && !h)) && `${mm}m`].filter(Boolean).join(' ')
}

/** Milliseconds → "01:02:03" (or "3d 01:02:03"). */
export function clock(ms: number): string {
  const t = Math.max(0, Math.floor(ms / 1000))
  const d = Math.floor(t / 86400)
  const pad = (n: number) => String(n).padStart(2, '0')
  const hms = `${pad(Math.floor((t % 86400) / 3600))}:${pad(Math.floor((t % 3600) / 60))}:${pad(t % 60)}`
  return d ? `${d}d ${hms}` : hms
}

export function figures(v: Verdict): string {
  const parts: string[] = []
  if (v.timeMs != null) parts.push(`${v.timeMs} ms`)
  if (v.memoryKb != null) parts.push(`${v.memoryKb} KB`)
  return parts.join(' · ')
}

/** Phase computed on the client clock, so pages flip without a refetch. */
export function phaseAt(c: Pick<Contest, 'startsAt' | 'endsAt'>, now: number) {
  if (now < new Date(c.startsAt).getTime()) return 'upcoming' as const
  if (now < new Date(c.endsAt).getTime()) return 'running' as const
  return 'ended' as const
}

export function initials(name: string): string {
  const parts = name.split(/[^\p{L}\p{N}]+/u).filter(Boolean)
  if (parts.length >= 2) return (parts[0][0] + parts[1][0]).toUpperCase()
  return name.slice(0, 2).toUpperCase()
}
