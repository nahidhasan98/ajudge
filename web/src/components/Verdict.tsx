import type { Verdict } from '../lib/types'
import { figures } from '../lib/format'

const cls: Record<string, string> = {
  AC: 'v-ac', WA: 'v-wa', PE: 'v-wa', TLE: 'v-tle', MLE: 'v-mle', OLE: 'v-tle', RE: 'v-re', CE: 'v-ce',
  QUEUED: 'v-q', RUNNING: 'v-run', JE: 'v-fail', OTHER: 'v-other', FROZEN: 'v-frozen',
}

const long: Record<string, string> = {
  AC: 'Accepted', WA: 'Wrong Answer', PE: 'Presentation Error', TLE: 'Time Limit Exceeded',
  MLE: 'Memory Limit Exceeded', OLE: 'Output Limit Exceeded', RE: 'Runtime Error', CE: 'Compilation Error',
  QUEUED: 'In queue', RUNNING: 'Running', JE: 'Judge Error', OTHER: 'Other', FROZEN: 'Frozen',
}

/** Verdict badge. Colour is never alone: the label always shows. */
export function VerdictBadge({ v, compact, large }: { v: Verdict; compact?: boolean; large?: boolean }) {
  let label = compact ? (v.status === 'QUEUED' ? 'Queue' : v.status === 'RUNNING' ? 'Running' : v.status) : long[v.status] ?? v.status
  if (v.status === 'RUNNING' && v.progress) label += ` ${v.progress.done}/${v.progress.total}`
  if (!compact && v.status === 'OTHER' && v.text) label = v.text
  return (
    <span
      className={`badge ${cls[v.status] ?? 'v-other'} ${large ? 'badge-lg' : ''}`}
      title={v.text || long[v.status]}
      aria-live={v.final ? undefined : 'polite'}
    >
      {label}
    </span>
  )
}

export function VerdictFigures({ v }: { v: Verdict }) {
  const f = figures(v)
  return f ? <span className="mono tnum subtle text-xs">{f}</span> : null
}
