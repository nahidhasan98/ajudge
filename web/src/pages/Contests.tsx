import { useQuery } from '@tanstack/react-query'
import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { CalendarClock, Plus } from 'lucide-react'
import { Empty, ErrorBox, SkelRows } from '../components/States'
import { api } from '../lib/api'
import { useMe } from '../lib/auth'
import { clock, dateTime, minutes, phaseAt } from '../lib/format'
import type { Contest, ContestPhase } from '../lib/types'
import { useNow } from '../lib/useNow'

const tabs: { phase: ContestPhase; label: string }[] = [
  { phase: 'running', label: 'Running' },
  { phase: 'upcoming', label: 'Upcoming' },
  { phase: 'ended', label: 'Finished' },
]
const PAGE = 20

export function ContestsPage() {
  const { phase = 'running', page = 1 } = useSearch({ strict: false }) as { phase?: ContestPhase; page?: number }
  const navigate = useNavigate()
  const me = useMe().data
  const q = useQuery({
    queryKey: ['contests', phase, page],
    queryFn: () => api.contests(phase, PAGE + 1, (page - 1) * PAGE),
    select: (d) => d.items,
  })
  const items = q.data?.slice(0, PAGE) ?? []
  const more = (q.data?.length ?? 0) > PAGE

  return (
    <div className="wrap py-8">
      <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="h1 mb-1">Contests</h1>
          <p className="muted m-0">ICPC-style contests built from problems on any supported judge.</p>
        </div>
        {me && (
          <Link to="/contests/new" className="btn btn-primary">
            <Plus size={14} /> Create contest
          </Link>
        )}
      </div>
      <div className="tabs mb-4" role="tablist">
        {tabs.map((t) => (
          <Link key={t.phase} to="/contests" search={{ phase: t.phase }} className="tab" role="tab" aria-selected={phase === t.phase}>
            {t.label}
          </Link>
        ))}
      </div>
      {q.isError ? (
        <ErrorBox error={q.error} retry={() => q.refetch()} />
      ) : !q.isPending && items.length === 0 ? (
        <Empty title={phase === 'running' ? 'No contest is running right now' : phase === 'upcoming' ? 'Nothing scheduled yet' : 'No finished contests'} icon={<CalendarClock size={22} />}>
          {me ? (
            <>
              Anyone with a confirmed email can <Link to="/contests/new">create a contest</Link>.
            </>
          ) : null}
        </Empty>
      ) : (
        <div className="tblwrap">
          <table className="tbl">
            <thead>
              <tr>
                <th>Contest</th>
                <th>Starts</th>
                <th className="r">Length</th>
                <th className="hide-sm">Author</th>
                <th className="r">Status</th>
              </tr>
            </thead>
            <tbody>
              {q.isPending ? <SkelRows rows={5} cols={5} /> : items.map((c) => <ContestRow key={c.id} c={c} />)}
            </tbody>
          </table>
        </div>
      )}
      {(page > 1 || more) && (
        <div className="pg mt-4 justify-center">
          <button disabled={page <= 1} onClick={() => navigate({ to: '/contests', search: { phase, page: page - 1 } })} aria-label="Previous page">
            ‹
          </button>
          <button aria-current="page">{page}</button>
          <button disabled={!more} onClick={() => navigate({ to: '/contests', search: { phase, page: page + 1 } })} aria-label="Next page">
            ›
          </button>
        </div>
      )}
    </div>
  )
}

function ContestRow({ c }: { c: Contest }) {
  return (
    <tr>
      <td className="max-w-[420px] truncate font-medium">
        <Link to="/contests/$id" params={{ id: String(c.id) }}>
          {c.title}
        </Link>
      </td>
      <td className="muted">{dateTime(c.startsAt)}</td>
      <td className="mono tnum r">{minutes(c.durationMinutes)}</td>
      <td className="muted hide-sm">{c.owner}</td>
      <td className="r">
        <PhasePill c={c} />
      </td>
    </tr>
  )
}

/** Live status pill with a countdown. */
export function PhasePill({ c }: { c: Pick<Contest, 'startsAt' | 'endsAt'> }) {
  const now = useNow()
  const ph = phaseAt(c, now)
  if (ph === 'running')
    return <span className="pill pill-live mono tnum">Ends in {clock(new Date(c.endsAt).getTime() - now)}</span>
  if (ph === 'upcoming')
    return <span className="pill pill-soon mono tnum">Starts in {clock(new Date(c.startsAt).getTime() - now)}</span>
  return <span className="pill">Finished</span>
}
