import { useQuery } from '@tanstack/react-query'
import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { Trophy } from 'lucide-react'
import { JudgeLogo } from '../components/Judge'
import { Empty, ErrorBox, SkelRows } from '../components/States'
import { api } from '../lib/api'
import { useMe } from '../lib/auth'
import { initials } from '../lib/format'

const PAGE = 50

export type LeaderboardSearch = { oj?: string; page?: number }

export function LeaderboardPage() {
  const { oj, page = 1 } = useSearch({ strict: false }) as LeaderboardSearch
  const navigate = useNavigate()
  const me = useMe().data
  const q = useQuery({ queryKey: ['leaderboard', oj, page], queryFn: () => api.leaderboard(oj, PAGE, (page - 1) * PAGE) })
  const judges = useQuery({ queryKey: ['judgeTotals'], queryFn: api.judgeTotals, select: (d) => d.items, staleTime: 5 * 60_000 })
  const pages = q.data ? Math.max(1, Math.ceil(q.data.total / PAGE)) : 1
  const go = (next: LeaderboardSearch) => navigate({ to: '/leaderboard', search: { oj: next.oj, page: next.page && next.page > 1 ? next.page : undefined } })

  return (
    <div className="wrap grid grid-cols-1 gap-6 py-8 lg:grid-cols-[1fr_300px]">
      <div className="min-w-0">
        <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
          <div>
            <h1 className="h1 mb-1">Leaderboard</h1>
            <p className="muted m-0">
              Ranked by distinct problems solved{oj ? ` on ${oj}` : ' on every judge'}. Equal counts share a rank; the earlier one to get there is listed first.
            </p>
          </div>
          {oj && (
            <button className="btn btn-sm" onClick={() => go({})}>
              All judges
            </button>
          )}
        </div>
        {q.isError ? (
          <ErrorBox error={q.error} retry={() => q.refetch()} />
        ) : q.data && q.data.items.length === 0 ? (
          <Empty title="Nobody has solved anything here yet" icon={<Trophy size={22} />} />
        ) : (
          <div className="tblwrap">
            <table className="tbl">
              <thead>
                <tr>
                  <th className="r" style={{ width: 64 }}>Rank</th>
                  <th>User</th>
                  <th className="r">Solved</th>
                </tr>
              </thead>
              <tbody>
                {!q.data ? (
                  <SkelRows rows={10} cols={3} />
                ) : (
                  q.data.items.map((e) => (
                    <tr key={e.username} className={me?.username === e.username ? 'me' : undefined}>
                      <td className="mono tnum r">
                        {e.rank <= 3 ? <span className="badge b-acc nodot">{e.rank}</span> : e.rank}
                      </td>
                      <td>
                        <span className="inline-flex min-w-0 items-center gap-2">
                          <span className="avatar">{initials(e.username)}</span>
                          <Link to="/users/$username" params={{ username: e.username }} className="font-medium">
                            {e.username}
                          </Link>
                          {e.fullName && <span className="muted hide-sm truncate">{e.fullName}</span>}
                        </span>
                      </td>
                      <td className="mono tnum r font-semibold">{e.solved}</td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        )}
        {pages > 1 && (
          <div className="pg mt-4 justify-center">
            <button disabled={page <= 1} onClick={() => go({ oj, page: page - 1 })} aria-label="Previous page">‹</button>
            <span className="mono">
              {page} / {pages}
            </span>
            <button disabled={page >= pages} onClick={() => go({ oj, page: page + 1 })} aria-label="Next page">›</button>
          </div>
        )}
      </div>
      <aside>
        <div className="card">
          <div className="card-h">
            <h2 className="card-t">By judge</h2>
            <span className="muted text-xs">problems solved</span>
          </div>
          <ul className="m-0 list-none p-1.5">
            {judges.data?.map((j) => (
              <li key={j.oj}>
                <button
                  className="flex w-full cursor-pointer items-center gap-2 rounded-md border-0 bg-transparent px-2.5 py-2 text-left text-[13px] text-text hover:bg-hover"
                  style={oj === j.oj ? { background: 'var(--accent-soft)', color: 'var(--accent-text)' } : undefined}
                  aria-pressed={oj === j.oj}
                  onClick={() => go({ oj: oj === j.oj ? undefined : j.oj })}
                >
                  <JudgeLogo oj={j.oj} />
                  <span className="flex-1 truncate">{j.oj}</span>
                  <span className="mono tnum muted" title={`${j.users} people`}>{j.problems}</span>
                </button>
              </li>
            ))}
          </ul>
        </div>
      </aside>
    </div>
  )
}
