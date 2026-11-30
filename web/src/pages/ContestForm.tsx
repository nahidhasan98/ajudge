import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useParams } from '@tanstack/react-router'
import { ArrowDown, ArrowUp, Plus, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { ErrorBox, Skel } from '../components/States'
import { toast } from '../components/Toast'
import { api } from '../lib/api'
import { useMe } from '../lib/auth'
import type { Contest, ContestInput } from '../lib/types'
import { RequireSignIn } from './Auth'
import { useJudges } from './Problems'

type Row = { key: number; oj: string; problemId: string }
let rowSeq = 0

/** "2026-12-01T18:00" in the browser's zone, for <input type=datetime-local>. */
function localInput(d: Date): string {
  const z = new Date(d.getTime() - d.getTimezoneOffset() * 60_000)
  return z.toISOString().slice(0, 16)
}

function initial(c?: Contest) {
  const start = c ? new Date(c.startsAt) : new Date(Math.ceil((Date.now() + 15 * 60_000) / (5 * 60_000)) * 5 * 60_000)
  const freeze = c?.freezeAt ? Math.round((new Date(c.endsAt).getTime() - new Date(c.freezeAt).getTime()) / 60_000) : 0
  return {
    title: c?.title ?? '',
    description: c?.description ?? '',
    start: localInput(start),
    hours: c ? Math.floor(c.durationMinutes / 60) : 2,
    mins: c ? c.durationMinutes % 60 : 0,
    freeze,
    rows: (c?.problems ?? []).map((p) => ({ key: ++rowSeq, oj: p.oj, problemId: p.problemId })) as Row[],
  }
}

export function NewContestPage() {
  return <ContestFormPage />
}

export function EditContestPage() {
  const { id } = useParams({ strict: false }) as { id: string }
  const q = useQuery({ queryKey: ['contest', Number(id)], queryFn: () => api.contest(Number(id)) })
  if (q.isError) return <div className="wrap py-8"><ErrorBox error={q.error} /></div>
  if (!q.data) return <div className="wrap py-8"><Skel w={240} h={24} /></div>
  return <ContestFormPage contest={q.data} />
}

function ContestFormPage({ contest }: { contest?: Contest }) {
  const me = useMe()
  const judges = useJudges()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [f, setF] = useState(() => initial(contest))
  useEffect(() => {
    if (!f.rows.length && judges.data?.length) setF((x) => ({ ...x, rows: [{ key: ++rowSeq, oj: judges.data[0], problemId: '' }] }))
  }, [judges.data, f.rows.length])

  const m = useMutation({
    mutationFn: () => {
      const body: ContestInput = {
        title: f.title.trim(),
        description: f.description,
        startsAt: new Date(f.start).toISOString(),
        durationMinutes: f.hours * 60 + f.mins,
        freezeMinutes: f.freeze,
        problems: f.rows.filter((r) => r.problemId.trim()).map((r) => ({ oj: r.oj, problemId: r.problemId.trim() })),
      }
      return contest ? api.updateContest(contest.id, body) : api.createContest(body)
    },
    onSuccess: (c) => {
      qc.invalidateQueries({ queryKey: ['contests'] })
      qc.setQueryData(['contest', c.id], c)
      toast('success', contest ? 'Contest saved' : 'Contest created')
      navigate({ to: '/contests/$id', params: { id: String(c.id) } })
    },
  })

  if (me.isPending) return null
  if (!me.data) return <RequireSignIn what="create a contest" />

  const setRow = (i: number, patch: Partial<Row>) => setF({ ...f, rows: f.rows.map((r, j) => (j === i ? { ...r, ...patch } : r)) })
  const move = (i: number, d: number) => {
    const rows = [...f.rows]
    ;[rows[i], rows[i + d]] = [rows[i + d], rows[i]]
    setF({ ...f, rows })
  }

  return (
    <div className="wrap max-w-3xl py-8">
      <nav className="mb-3 text-[13px] muted" aria-label="Breadcrumb">
        <Link to="/contests">Contests</Link> <span className="subtle">/</span> {contest ? 'Edit' : 'New'}
      </nav>
      <h1 className="h1 mb-6">{contest ? 'Edit contest' : 'Create a contest'}</h1>
      <form className="flex flex-col gap-6" onSubmit={(e) => (e.preventDefault(), m.mutate())}>
        <div className="card flex flex-col gap-4 p-5">
          <label className="field">
            <span className="label">Title</span>
            <input className="input" required maxLength={120} value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} />
          </label>
          <label className="field">
            <span className="label">Description</span>
            <textarea className="input textarea" maxLength={10000} value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} placeholder="Rules, prizes, who it is for… (optional)" />
          </label>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <label className="field">
              <span className="label">Starts at</span>
              <input className="input" type="datetime-local" required value={f.start} onChange={(e) => setF({ ...f, start: e.target.value })} />
              <span className="help">Your local time.</span>
            </label>
            <div className="field">
              <span className="label">Length</span>
              <div className="flex items-center gap-2">
                <input className="input mono" type="number" min={0} max={720} aria-label="Hours" value={f.hours} onChange={(e) => setF({ ...f, hours: Number(e.target.value) })} />
                <span className="muted">h</span>
                <input className="input mono" type="number" min={0} max={59} aria-label="Minutes" value={f.mins} onChange={(e) => setF({ ...f, mins: Number(e.target.value) })} />
                <span className="muted">m</span>
              </div>
              <span className="help">10 minutes to 30 days.</span>
            </div>
            <label className="field">
              <span className="label">Freeze standings (minutes before the end)</span>
              <input className="input mono" type="number" min={0} value={f.freeze} onChange={(e) => setF({ ...f, freeze: Number(e.target.value) })} />
              <span className="help">0 for no freeze.</span>
            </label>
          </div>
        </div>

        <div className="card">
          <div className="card-h">
            <h2 className="card-t">Problems</h2>
            <span className="muted text-xs">{f.rows.length} / 26 · labelled A, B, C… in this order</span>
          </div>
          <ol className="m-0 flex list-none flex-col gap-2 p-4">
            {f.rows.map((r, i) => (
              <li key={r.key} className="flex flex-wrap items-center gap-2">
                <span className="mono w-6 font-semibold">{String.fromCharCode(65 + i)}</span>
                <select className="select w-36" aria-label={`Judge for problem ${String.fromCharCode(65 + i)}`} value={r.oj} onChange={(e) => setRow(i, { oj: e.target.value })}>
                  {judges.data?.map((j) => <option key={j}>{j}</option>)}
                </select>
                <input className="input mono !w-36" placeholder="Problem ID" aria-label={`Problem ID for ${String.fromCharCode(65 + i)}`} value={r.problemId} onChange={(e) => setRow(i, { problemId: e.target.value })} />
                <ProblemTitle oj={r.oj} id={r.problemId.trim()} />
                <div className="flex gap-1">
                  <button type="button" className="btn btn-ghost btn-sm btn-icon" disabled={i === 0} onClick={() => move(i, -1)} aria-label="Move up"><ArrowUp size={14} /></button>
                  <button type="button" className="btn btn-ghost btn-sm btn-icon" disabled={i === f.rows.length - 1} onClick={() => move(i, 1)} aria-label="Move down"><ArrowDown size={14} /></button>
                  <button type="button" className="btn btn-danger btn-sm btn-icon" onClick={() => setF({ ...f, rows: f.rows.filter((_, j) => j !== i) })} aria-label="Remove"><X size={14} /></button>
                </div>
              </li>
            ))}
          </ol>
          <div className="px-4 pb-4">
            <button
              type="button"
              className="btn btn-sm"
              disabled={f.rows.length >= 26}
              onClick={() => setF({ ...f, rows: [...f.rows, { key: ++rowSeq, oj: f.rows.at(-1)?.oj ?? judges.data?.[0] ?? '', problemId: '' }] })}
            >
              <Plus size={14} /> Add problem
            </button>
          </div>
        </div>

        {m.isError && <ErrorBox error={m.error} />}
        <div className="flex justify-end gap-2">
          <Link to={contest ? '/contests/$id' : '/contests'} params={contest ? { id: String(contest.id) } : undefined} className="btn btn-ghost">
            Cancel
          </Link>
          <button className="btn btn-primary" disabled={m.isPending}>
            {m.isPending ? 'Checking problems…' : contest ? 'Save contest' : 'Create contest'}
          </button>
        </div>
      </form>
    </div>
  )
}

/** Looks the problem up so the owner sees it is the right one. */
function ProblemTitle({ oj, id }: { oj: string; id: string }) {
  const [debounced, setDebounced] = useState(id)
  useEffect(() => {
    const t = setTimeout(() => setDebounced(id), 500)
    return () => clearTimeout(t)
  }, [id])
  const q = useQuery({
    queryKey: ['problem', oj, debounced],
    queryFn: () => api.problem(oj, debounced),
    enabled: !!oj && !!debounced,
    staleTime: 30 * 60_000,
    retry: false,
  })
  if (!id) return <span className="flex-1" />
  return (
    <span className="min-w-0 flex-1 truncate text-[13px]">
      {q.isFetching ? (
        <span className="subtle">Looking up…</span>
      ) : q.isError ? (
        <span className="err">Not found</span>
      ) : q.data ? (
        <span title={q.data.title}>
          {q.data.title}
          {!q.data.submitAllowed && <span className="err ml-2">no AJudge submit</span>}
        </span>
      ) : null}
    </span>
  )
}
