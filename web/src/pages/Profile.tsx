import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { Link, useParams } from '@tanstack/react-router'
import { Trophy } from 'lucide-react'
import { Heatmap } from '../components/Heatmap'
import { JudgeLogo } from '../components/Judge'
import { ErrorBox, Skel } from '../components/States'
import { SubmissionTable } from '../components/SubmissionTable'
import { api, ApiError } from '../lib/api'
import { useMe } from '../lib/auth'
import { initials } from '../lib/format'
import type { Profile } from '../lib/types'

const tz = (() => {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone
  } catch {
    return undefined
  }
})()

const verdictOrder: { key: string; label: string; color: string }[] = [
  { key: 'AC', label: 'Accepted', color: 'var(--success)' },
  { key: 'WA', label: 'Wrong answer', color: 'var(--danger)' },
  { key: 'TLE', label: 'Time limit', color: 'var(--warning)' },
  { key: 'MLE', label: 'Memory limit', color: 'color-mix(in srgb, var(--warning) 60%, var(--surface))' },
  { key: 'RE', label: 'Runtime error', color: 'var(--purple)' },
  { key: 'CE', label: 'Compile error', color: 'color-mix(in srgb, var(--purple) 55%, var(--surface))' },
  { key: 'PE', label: 'Presentation', color: 'color-mix(in srgb, var(--danger) 55%, var(--surface))' },
]

export function ProfilePage() {
  const { username } = useParams({ strict: false }) as { username: string }
  const me = useMe().data
  const q = useQuery({ queryKey: ['profile', username, tz], queryFn: () => api.profile(username, tz) })
  const subs = useInfiniteQuery({
    queryKey: ['submissions', 'user', username],
    queryFn: ({ pageParam }) => api.submissions({ user: username, before: pageParam, limit: 20 }),
    initialPageParam: null as number | null,
    getNextPageParam: (last) => last.nextBefore,
    enabled: q.isSuccess,
  })

  if (q.isError)
    return (
      <div className="wrap py-8">
        {q.error instanceof ApiError && q.error.status === 404 ? (
          <div className="card p-10 text-center">
            <p className="m-0 font-medium">No user called “{username}”.</p>
            <Link to="/leaderboard" className="mt-3 inline-block">See the leaderboard</Link>
          </div>
        ) : (
          <ErrorBox error={q.error} retry={() => q.refetch()} />
        )}
      </div>
    )
  const p = q.data
  return (
    <div className="wrap py-8">
      {!p ? (
        <div className="flex items-center gap-4">
          <span className="skel h-16 w-16 !rounded-full" />
          <div className="flex flex-col gap-2">
            <Skel w={180} h={22} />
            <Skel w={120} />
          </div>
        </div>
      ) : (
        <>
          <header className="mb-8 flex flex-wrap items-center gap-4">
            <span className="avatar !h-16 !w-16 !text-xl">{initials(p.username)}</span>
            <div className="min-w-0 flex-1">
              <h1 className="h1 flex flex-wrap items-center gap-2">
                {p.username}
                {me?.username === p.username && <span className="badge b-acc nodot">You</span>}
              </h1>
              <p className="muted m-0 mt-1">
                {p.fullName && <span className="text-text">{p.fullName} · </span>}
                Joined {new Date(p.joinedAt).toLocaleDateString(undefined, { month: 'long', year: 'numeric' })}
              </p>
            </div>
            {p.rank && (
              <Link to="/leaderboard" className="pill pill-soon !h-8 !px-3 !no-underline" title="Rank by problems solved">
                <Trophy size={14} /> Rank #{p.rank}
              </Link>
            )}
          </header>

          <section className="mb-6 grid grid-cols-2 gap-3 md:grid-cols-4" aria-label="Totals">
            <Stat label="Problems solved" value={p.solved} accent />
            <Stat label="Tried, not solved" value={Math.max(0, p.tried - p.solved)} />
            <Stat label="Submissions" value={p.submissions} />
            <Stat label="Accepted" value={p.submissions ? `${Math.round((p.accepted / p.submissions) * 100)}%` : '—'} sub={`${p.accepted} of ${p.submissions}`} />
          </section>

          <section className="card mb-6">
            <div className="card-h">
              <h2 className="card-t">Activity</h2>
            </div>
            <div className="p-4">
              <Heatmap days={p.activity} tz={p.timeZone} />
            </div>
          </section>

          <div className="mb-8 grid grid-cols-1 gap-6 lg:grid-cols-2">
            <JudgesCard p={p} />
            <VerdictsCard p={p} />
          </div>

          <section>
            <div className="mb-3 flex items-center justify-between">
              <h2 className="h2">Recent submissions</h2>
              <Link to="/submissions" search={{ user: p.username }} className="text-[13px]">
                All submissions
              </Link>
            </div>
            <SubmissionTable q={subs} me={me?.username} />
          </section>
        </>
      )}
    </div>
  )
}

function Stat({ label, value, sub, accent }: { label: string; value: number | string; sub?: string; accent?: boolean }) {
  return (
    <div className="card px-4 py-3">
      <div className="label">{label}</div>
      <div className={`mono tnum mt-1 text-2xl font-semibold ${accent ? 'text-accent-text' : ''}`}>{value}</div>
      {sub && <div className="mono tnum text-xs subtle">{sub}</div>}
    </div>
  )
}

function JudgesCard({ p }: { p: Profile }) {
  const top = p.judges[0]?.solved ?? 0
  return (
    <section className="card">
      <div className="card-h">
        <h2 className="card-t">Solved by judge</h2>
        <span className="muted text-xs">{p.judges.length} judges</span>
      </div>
      {p.judges.length === 0 ? (
        <p className="muted m-0 p-4 text-[13px]">Nothing solved yet.</p>
      ) : (
        <ul className="m-0 flex list-none flex-col gap-2.5 p-4">
          {p.judges.map((j) => (
            <li key={j.oj} className="grid grid-cols-[120px_1fr_40px] items-center gap-3 text-[13px]">
              <span className="flex min-w-0 items-center gap-2 truncate">
                <JudgeLogo oj={j.oj} />
                {j.oj}
              </span>
              <span className="h-2 overflow-hidden rounded-full bg-raised">
                <span className="block h-full rounded-full bg-accent" style={{ width: `${(j.solved / top) * 100}%` }} />
              </span>
              <span className="mono tnum text-right">{j.solved}</span>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

function VerdictsCard({ p }: { p: Profile }) {
  const known = new Set(verdictOrder.map((v) => v.key))
  const rows = [
    ...verdictOrder.map((v) => ({ ...v, n: p.verdicts[v.key] ?? 0 })),
    { key: 'other', label: 'Other', color: 'var(--border-strong)', n: Object.entries(p.verdicts).reduce((a, [k, n]) => (known.has(k) ? a : a + n), 0) },
  ].filter((r) => r.n > 0)
  const total = rows.reduce((a, r) => a + r.n, 0)
  return (
    <section className="card">
      <div className="card-h">
        <h2 className="card-t">Verdicts</h2>
        <span className="muted text-xs">{total} judged</span>
      </div>
      {total === 0 ? (
        <p className="muted m-0 p-4 text-[13px]">No verdicts yet.</p>
      ) : (
        <div className="p-4">
          <div className="mb-4 flex h-3 overflow-hidden rounded-full" role="img" aria-label="Verdict breakdown">
            {rows.map((r) => (
              <span key={r.key} style={{ width: `${(r.n / total) * 100}%`, background: r.color }} title={`${r.label}: ${r.n}`} />
            ))}
          </div>
          <ul className="m-0 grid list-none grid-cols-2 gap-x-6 gap-y-2 p-0 text-[13px]">
            {rows.map((r) => (
              <li key={r.key} className="flex items-center gap-2">
                <span className="h-2.5 w-2.5 flex-none rounded-sm" style={{ background: r.color }} />
                <span className="flex-1 truncate">{r.label}</span>
                <span className="mono tnum muted">{r.n}</span>
                <span className="mono tnum w-10 text-right subtle">{Math.round((r.n / total) * 100)}%</span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  )
}
