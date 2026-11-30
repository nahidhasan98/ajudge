import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, Outlet, useNavigate, useParams, useRouterState } from '@tanstack/react-router'
import { Lock, Pencil, Snowflake, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Confirm } from '../components/Dialog'
import { JudgeChip } from '../components/Judge'
import { Empty, ErrorBox, Skel } from '../components/States'
import { SubmissionTable } from '../components/SubmissionTable'
import { toast } from '../components/Toast'
import { api } from '../lib/api'
import { useMe } from '../lib/auth'
import { clock, dateTime, minutes, phaseAt } from '../lib/format'
import { useMergeSubmission, useSubmissionStream } from '../lib/live'
import type { Contest, Standings } from '../lib/types'
import { useNow } from '../lib/useNow'
import { PhasePill } from './Contests'

export function useContestId() {
  const { id } = useParams({ strict: false }) as { id: string }
  return Number(id)
}

export function useContest(id: number) {
  const now = useNow(5000)
  return useQuery({
    queryKey: ['contest', id],
    queryFn: () => api.contest(id),
    // Refetch when the start passes so the hidden problems appear.
    refetchInterval: (q) => {
      const c = q.state.data
      if (!c || !c.problemsHidden) return false
      return new Date(c.startsAt).getTime() - now < 60_000 ? 3000 : 30_000
    },
  })
}

/** Contest shell: header, timer, tabs, and the live stream for the contest. */
export function ContestLayout() {
  const id = useContestId()
  const q = useContest(id)
  const qc = useQueryClient()
  const merge = useMergeSubmission()
  const path = useRouterState({ select: (s) => s.location.pathname })
  const inProblem = /\/problems\/[^/]+$/.test(path)

  useSubmissionStream(
    `/api/v1/contests/${id}/stream`,
    (s) => {
      merge(s)
      qc.invalidateQueries({ queryKey: ['standings', id] })
    },
    () => {
      qc.invalidateQueries({ queryKey: ['standings', id] })
      qc.invalidateQueries({ queryKey: ['submissions', 'contest', id] })
    },
  )

  if (q.isError) return <div className="wrap py-8"><ErrorBox error={q.error} retry={() => q.refetch()} /></div>
  const c = q.data
  return (
    <>
      <div className="border-b border-border bg-surface">
        <div className={`${inProblem ? 'max-w-[1440px] px-4' : 'wrap'} mx-auto pt-5`}>
          {!c ? (
            <Skel w={320} h={24} />
          ) : (
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0">
                <nav className="mb-1 text-[13px] muted" aria-label="Breadcrumb">
                  <Link to="/contests">Contests</Link> <span className="subtle">/</span> #{c.id}
                </nav>
                <h1 className={inProblem ? 'h2' : 'h1'}>{c.title}</h1>
              </div>
              <ContestClock c={c} />
            </div>
          )}
          <div className="tabs mt-3 !border-b-0" role="tablist">
            <TabLink to="/contests/$id" id={id} label="Problems" exact />
            <TabLink to="/contests/$id/submissions" id={id} label="Submissions" />
            <TabLink to="/contests/$id/standings" id={id} label="Standings" />
          </div>
        </div>
      </div>
      <Outlet />
    </>
  )
}

function TabLink({ to, id, label, exact }: { to: '/contests/$id' | '/contests/$id/submissions' | '/contests/$id/standings'; id: number; label: string; exact?: boolean }) {
  return (
    <Link
      to={to}
      params={{ id: String(id) }}
      className="tab"
      role="tab"
      activeOptions={{ exact: !!exact }}
      activeProps={{ 'aria-selected': true }}
      inactiveProps={{ 'aria-selected': false }}
    >
      {label}
    </Link>
  )
}

function ContestClock({ c }: { c: Contest }) {
  const now = useNow()
  const ph = phaseAt(c, now)
  const start = new Date(c.startsAt).getTime()
  const end = new Date(c.endsAt).getTime()
  const frozen = c.freezeAt && now >= new Date(c.freezeAt).getTime() && now < end
  const pct = ph === 'running' ? ((now - start) / (end - start)) * 100 : ph === 'ended' ? 100 : 0
  return (
    <div className="flex min-w-[220px] flex-col items-end gap-1.5">
      <div className="flex items-center gap-2">
        {frozen && (
          <span className="badge v-frozen" title="Standings are frozen until the end">
            <Snowflake size={12} /> Frozen
          </span>
        )}
        <PhasePill c={c} />
      </div>
      {ph !== 'upcoming' && (
        <div className="h-1 w-full overflow-hidden rounded-full bg-raised" role="progressbar" aria-valuenow={Math.round(pct)} aria-valuemin={0} aria-valuemax={100} aria-label="Contest progress">
          <div className="h-full bg-accent" style={{ width: `${pct}%` }} />
        </div>
      )}
    </div>
  )
}

/** Overview: details, the problem list, owner actions. */
export function ContestOverview() {
  const id = useContestId()
  const q = useContest(id)
  const me = useMe().data
  const now = useNow()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const [confirm, setConfirm] = useState(false)
  const del = useMutation({
    mutationFn: () => api.deleteContest(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['contests'] })
      toast('success', 'Contest deleted')
      navigate({ to: '/contests' })
    },
    onError: (e) => toast('error', 'Could not delete', e.message),
  })
  const standings = useQuery({ queryKey: ['standings', id], queryFn: () => api.standings(id), enabled: !!q.data && !q.data.problemsHidden })
  const c = q.data
  if (!c) return null
  const owner = me?.username === c.owner
  const ph = phaseAt(c, now)
  const stat = (label: string) => standings.data?.problems.find((p) => p.label === label)
  const mineCell = (label: string) => standings.data?.rows.find((r) => r.username === me?.username)?.cells.find((x) => x.label === label)

  return (
    <div className="wrap grid grid-cols-1 gap-6 py-6 lg:grid-cols-[1fr_300px]">
      <div className="min-w-0">
        {c.problemsHidden || !c.problems ? (
          <Empty title="Problems appear when the contest starts" icon={<Lock size={22} />}>
            Starts {dateTime(c.startsAt)} · in <span className="mono tnum">{clock(new Date(c.startsAt).getTime() - now)}</span>
          </Empty>
        ) : (
          <div className="tblwrap">
            <table className="tbl">
              <thead>
                <tr>
                  <th style={{ width: 48 }}>#</th>
                  <th>Problem</th>
                  <th className="hide-sm">Judge</th>
                  <th className="r">Solved</th>
                </tr>
              </thead>
              <tbody>
                {c.problems.map((p) => {
                  const cell = mineCell(p.label)
                  const s = stat(p.label)
                  return (
                    <tr key={p.label} className={cell?.solved ? 'me' : undefined}>
                      <td className="mono font-semibold">{p.label}</td>
                      <td className="max-w-[360px] truncate">
                        <Link to="/contests/$id/problems/$label" params={{ id: String(id), label: p.label }}>
                          {p.title || p.problemId}
                        </Link>
                        {cell?.solved && <span className="badge v-ac ml-2">Solved</span>}
                        {cell && !cell.solved && cell.tries > 0 && <span className="badge v-wa ml-2">{cell.tries} wrong</span>}
                      </td>
                      <td className="hide-sm">
                        {owner || ph === 'ended' ? (
                          <span className="inline-flex items-center gap-2">
                            <JudgeChip oj={p.oj} /> <span className="mono muted">{p.problemId}</span>
                          </span>
                        ) : (
                          <JudgeChip oj={p.oj} />
                        )}
                      </td>
                      <td className="mono tnum r muted">{s ? `${s.solved} / ${s.tried}` : '—'}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>
      <aside className="flex flex-col gap-4">
        <div className="card">
          <dl className="m-0 grid grid-cols-[90px_1fr] gap-y-2 p-4 text-[13px]">
            <dt className="muted">Starts</dt>
            <dd className="m-0">{dateTime(c.startsAt)}</dd>
            <dt className="muted">Ends</dt>
            <dd className="m-0">{dateTime(c.endsAt)}</dd>
            <dt className="muted">Length</dt>
            <dd className="m-0">{minutes(c.durationMinutes)}</dd>
            {c.freezeAt && (
              <>
                <dt className="muted">Freeze</dt>
                <dd className="m-0">{dateTime(c.freezeAt)}</dd>
              </>
            )}
            <dt className="muted">Author</dt>
            <dd className="m-0">
              <Link to="/users/$username" params={{ username: c.owner }}>{c.owner}</Link>
            </dd>
          </dl>
          {c.description && <p className="m-0 border-t border-border p-4 text-[13px] whitespace-pre-wrap">{c.description}</p>}
          <p className="m-0 border-t border-border p-4 text-xs muted">
            ICPC rules: most problems solved wins; ties go to the lower penalty (minutes to each accept + 20 per wrong try before it). Compile errors don't count.
          </p>
        </div>
        {owner && ph === 'upcoming' && (
          <div className="flex gap-2">
            <Link to="/contests/$id/edit" params={{ id: String(id) }} className="btn flex-1">
              <Pencil size={14} /> Edit
            </Link>
            <button className="btn btn-danger flex-1" onClick={() => setConfirm(true)}>
              <Trash2 size={14} /> Delete
            </button>
          </div>
        )}
      </aside>
      {confirm && (
        <Confirm title="Delete this contest?" confirm="Delete contest" danger busy={del.isPending} onConfirm={() => del.mutate()} onCancel={() => setConfirm(false)}>
          “{c.title}” will be removed. This can't be undone.
        </Confirm>
      )}
    </div>
  )
}

export function ContestSubmissionsPage() {
  const id = useContestId()
  const me = useMe().data
  const [mine, setMine] = useState(false)
  const c = useContest(id).data
  const now = useNow()
  const q = useInfiniteQuery({
    queryKey: ['submissions', 'contest', id, mine],
    queryFn: ({ pageParam }) => api.contestSubmissions(id, { mine: mine && !!me, before: pageParam }),
    initialPageParam: null as number | null,
    getNextPageParam: (last) => last.nextBefore,
  })
  return (
    <div className="wrap py-6">
      {me && (
        <div className="mb-4 flex justify-end">
          <div className="seg">
            <button aria-pressed={!mine} onClick={() => setMine(false)}>Everyone</button>
            <button aria-pressed={mine} onClick={() => setMine(true)}>Mine</button>
          </div>
        </div>
      )}
      {c?.freezeAt && phaseAt(c, now) === 'running' && now >= new Date(c.freezeAt).getTime() && (
        <div className="notice notice-info mb-4">
          <Snowflake size={16} />
          <span>Standings are frozen. Other contestants' verdicts from now on show as Frozen until the contest ends.</span>
        </div>
      )}
      <SubmissionTable q={q} contest={id} me={me?.username} />
    </div>
  )
}

export function StandingsPage() {
  const id = useContestId()
  const me = useMe().data
  const q = useQuery({ queryKey: ['standings', id], queryFn: () => api.standings(id), refetchInterval: 60_000 })
  if (q.isError) return <div className="wrap py-6"><ErrorBox error={q.error} retry={() => q.refetch()} /></div>
  if (!q.data) return <div className="wrap py-6"><Skel w="100%" h={200} /></div>
  return <StandingsTable s={q.data} me={me?.username} id={id} />
}

function StandingsTable({ s, me, id }: { s: Standings; me?: string; id: number }) {
  if (s.contest.problemsHidden)
    return (
      <div className="wrap py-6">
        <Empty title="Standings appear when the contest starts" icon={<Lock size={22} />} />
      </div>
    )
  return (
    <div className="mx-auto max-w-[1440px] px-4 py-6">
      {s.frozen && (
        <div className="notice notice-info mb-4">
          <Snowflake size={16} />
          <span>The standings are frozen. Tries after the freeze show as pending (?) until the contest ends.</span>
        </div>
      )}
      {s.rows.length === 0 ? (
        <Empty title="No submissions yet" />
      ) : (
        <div className="tblwrap scroll max-h-[calc(100vh-220px)]">
          <table className="stand w-full">
            <thead>
              <tr>
                <th className="stk left-0 w-14 text-right">#</th>
                <th className="stk left-14 text-left">Contestant</th>
                <th className="w-16 text-right">Solved</th>
                <th className="w-20 text-right">Penalty</th>
                {s.problems.map((p) => (
                  <th key={p.label} className="w-[76px] text-center" title={p.title}>
                    <Link to="/contests/$id/problems/$label" params={{ id: String(id), label: p.label }} className="mono !text-text">
                      {p.label}
                    </Link>
                    <div className="mono mt-0.5 text-[11px] font-normal subtle">
                      {p.solved}/{p.tried}
                    </div>
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {s.rows.map((r) => {
                const self = r.username === me
                const bg = self ? { background: 'color-mix(in srgb, var(--accent) 10%, var(--surface))' } : undefined
                return (
                  <tr key={r.username}>
                    <td className="stk left-0 mono tnum pr-3 text-right" style={bg}>{r.rank}</td>
                    <td className="stk left-14 px-3 font-medium" style={bg}>
                      <Link to="/users/$username" params={{ username: r.username }} className="!text-text">
                        {r.username}
                      </Link>
                      {self && <span className="badge b-acc nodot ml-2">You</span>}
                    </td>
                    <td className="mono tnum pr-3 text-right font-semibold" style={bg}>{r.solved}</td>
                    <td className="mono tnum pr-3 text-right muted" style={bg}>{r.penalty}</td>
                    {r.cells.map((cell) => (
                      <td key={cell.label} className="p-0">
                        <StandingCellView cell={cell} />
                      </td>
                    ))}
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}

function StandingCellView({ cell }: { cell: Standings['rows'][number]['cells'][number] }) {
  if (cell.solved)
    return (
      <div className={`cell ${cell.first ? 'cell-first' : 'cell-ac'}`} title={cell.first ? 'First to solve' : undefined}>
        <span>+{cell.tries || ''}</span>
        <small>{cell.solvedAt}</small>
      </div>
    )
  if (cell.pending > 0)
    return (
      <div className="cell cell-pend" title={`${cell.pending} pending`}>
        <span>{cell.tries ? `−${cell.tries}` : ''}?</span>
        <small>+{cell.pending}</small>
      </div>
    )
  if (cell.tries > 0)
    return (
      <div className="cell cell-wa">
        <span>−{cell.tries}</span>
      </div>
    )
  return <div className="cell" />
}
