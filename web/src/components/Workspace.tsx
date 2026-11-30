import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Check, Copy, ExternalLink, GripVertical } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { api, type SubmissionQuery } from '../lib/api'
import { useMe } from '../lib/auth'
import { timeAgo } from '../lib/format'
import type { Page, Problem, Submission } from '../lib/types'
import { CodeEditor } from './CodeEditor'
import { JudgeChip } from './Judge'
import { Statement } from './Statement'
import { ErrorBox, Skel } from './States'
import { toast } from './Toast'
import { VerdictBadge, VerdictFigures } from './Verdict'

type Props = {
  oj: string
  id: string
  /** Contest label ("A"); shown before the title. */
  label?: string
  /** Breadcrumb or contest bar above the title. */
  top?: ReactNode
  /** Why submitting is not possible right now, if it is not. */
  blocked?: ReactNode
  submit: (languageId: string, source: string) => Promise<Submission>
  /** Lists the viewer's submissions for this problem. */
  mine: { key: unknown[]; fetch: (q: SubmissionQuery) => Promise<Page<Submission>> }
}

const draftKey = (oj: string, id: string) => `aj-draft:${oj}:${id}`
const langKey = (oj: string) => `aj-lang:${oj}`

function load(k: string): string {
  try {
    return localStorage.getItem(k) ?? ''
  } catch {
    return ''
  }
}
function save(k: string, v: string) {
  try {
    if (v) localStorage.setItem(k, v)
    else localStorage.removeItem(k)
  } catch {
    /* quota or private mode */
  }
}

export function ProblemWorkspace(p: Props) {
  const problem = useQuery({ queryKey: ['problem', p.oj, p.id], queryFn: () => api.problem(p.oj, p.id), staleTime: 30 * 60_000 })
  const [pane, setPane] = useState<'statement' | 'code'>('statement')
  const [left, setLeft] = useState(52) // % width of the statement pane
  const grid = useRef<HTMLDivElement>(null)

  const drag = (e: React.PointerEvent) => {
    const el = grid.current
    if (!el) return
    e.preventDefault()
    const box = el.getBoundingClientRect()
    const move = (ev: PointerEvent) => setLeft(Math.min(75, Math.max(25, ((ev.clientX - box.left) / box.width) * 100)))
    const up = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
  }

  return (
    <>
      <div className="seg only-md m-3" role="tablist">
        <button aria-pressed={pane === 'statement'} onClick={() => setPane('statement')}>
          Statement
        </button>
        <button aria-pressed={pane === 'code'} onClick={() => setPane('code')}>
          Code
        </button>
      </div>
      <div ref={grid} className="split" style={{ gridTemplateColumns: `minmax(0,${left}fr) 8px minmax(0,${100 - left}fr)` }}>
        <section className={`pane scroll ${pane === 'statement' ? 'on' : ''}`} aria-label="Statement">
          <div className="px-6 py-6">
            {p.top}
            {problem.isError ? (
              <ErrorBox error={problem.error} retry={() => problem.refetch()} />
            ) : problem.isPending ? (
              <StatementSkeleton />
            ) : (
              <ProblemText problem={problem.data} label={p.label} />
            )}
          </div>
        </section>
        <button
          className="handle hide-md"
          aria-label="Resize panes"
          onPointerDown={drag}
          onKeyDown={(e) => {
            if (e.key === 'ArrowLeft') setLeft((l) => Math.max(25, l - 3))
            if (e.key === 'ArrowRight') setLeft((l) => Math.min(75, l + 3))
          }}
        >
          <GripVertical size={14} />
        </button>
        <section className={`pane border-l border-border bg-surface ${pane === 'code' ? 'on' : ''}`} aria-label="Code">
          <CodePane {...p} problem={problem.data} />
        </section>
      </div>
    </>
  )
}

function StatementSkeleton() {
  return (
    <div className="flex flex-col gap-3" aria-busy="true">
      <Skel w="60%" h={22} />
      <Skel w="40%" />
      <div className="h-4" />
      {Array.from({ length: 8 }, (_, i) => (
        <Skel key={i} w={`${70 + ((i * 13) % 30)}%`} />
      ))}
    </div>
  )
}

function ProblemText({ problem, label }: { problem: Problem; label?: string }) {
  const lim = problem.limits
  return (
    <article>
      <h1 className="h1 mb-2">
        {label && <span className="mono muted mr-2">{label}.</span>}
        {problem.title || problem.id}
      </h1>
      <div className="mb-6 flex flex-wrap items-center gap-2 text-[13px]">
        <JudgeChip oj={problem.oj} />
        <span className="mono muted">{problem.id}</span>
        {problem.originUrl && (
          <a href={problem.originUrl} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1">
            Original <ExternalLink size={12} />
          </a>
        )}
        {lim.time && <span className="badge b-n nodot">Time {lim.time}</span>}
        {lim.memory && <span className="badge b-n nodot">Memory {lim.memory}</span>}
        {lim.source && <span className="badge b-n nodot">Source {lim.source}</span>}
      </div>
      {problem.sections.map((s, i) => (
        <section key={i}>
          {s.title && <h2 className="mt-7 mb-2 text-sm font-semibold">{s.title}</h2>}
          <Statement html={s.html} />
        </section>
      ))}
      {problem.samples.length > 0 && (
        <section>
          <h2 className="mt-7 mb-3 text-sm font-semibold">Samples</h2>
          <div className="flex flex-col gap-3">
            {problem.samples.map((s, i) => (
              <div key={i} className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <Sample title={`Input ${problem.samples.length > 1 ? i + 1 : ''}`} text={s.input} />
                <Sample title={`Output ${problem.samples.length > 1 ? i + 1 : ''}`} text={s.output} />
              </div>
            ))}
          </div>
        </section>
      )}
    </article>
  )
}

function Sample({ title, text }: { title: string; text: string }) {
  const [done, setDone] = useState(false)
  return (
    <div className="sample">
      <div className="sample-h">
        <span>{title}</span>
        <button
          className="btn btn-ghost btn-sm btn-icon"
          aria-label={`Copy ${title.toLowerCase()}`}
          onClick={async () => {
            await navigator.clipboard.writeText(text)
            setDone(true)
            setTimeout(() => setDone(false), 1500)
          }}
        >
          {done ? <Check size={14} /> : <Copy size={14} />}
        </button>
      </div>
      <pre>{text}</pre>
    </div>
  )
}

function CodePane(p: Props & { problem?: Problem }) {
  const me = useMe().data
  const [tab, setTab] = useState<'code' | 'mine'>('code')
  const langs = useQuery({
    queryKey: ['languages', p.oj, p.id],
    queryFn: () => api.languages(p.oj, p.id),
    staleTime: 60 * 60_000,
    enabled: !!p.problem?.submitAllowed,
    select: (d) => d.items,
  })
  const [lang, setLang] = useState(() => load(langKey(p.oj)))
  const [source, setSource] = useState(() => load(draftKey(p.oj, p.id)))
  const [busy, setBusy] = useState(false)
  const qc = useQueryClient()

  // Keep the chosen language valid for this problem.
  useEffect(() => {
    if (langs.data && langs.data.length && !langs.data.some((l) => l.id === lang)) setLang(langs.data[0].id)
  }, [langs.data, lang])
  useEffect(() => {
    const t = setTimeout(() => save(draftKey(p.oj, p.id), source), 400)
    return () => clearTimeout(t)
  }, [source, p.oj, p.id])

  const langName = langs.data?.find((l) => l.id === lang)?.name ?? ''
  const canSubmit = !!me && me.emailVerified && !p.blocked && !!p.problem?.submitAllowed && !!lang && source.trim() !== '' && !busy

  const submit = useCallback(async () => {
    if (!canSubmit) return
    setBusy(true)
    try {
      await p.submit(lang, source)
      save(langKey(p.oj), lang)
      toast('info', 'Submitted', 'The verdict will appear here as soon as the judge answers.')
      qc.invalidateQueries({ queryKey: ['submissions'] })
      setTab('mine')
    } catch (e) {
      toast('error', 'Submit failed', e instanceof Error ? e.message : undefined)
    } finally {
      setBusy(false)
    }
  }, [canSubmit, p, lang, source, qc])

  let note: ReactNode = null
  if (p.problem && !p.problem.submitAllowed) note = 'This judge does not accept submissions through AJudge for this problem. Solve it on the original site.'
  else if (p.blocked) note = p.blocked
  else if (!me) note = (
    <>
      <Link to="/login" search={{ redirect: location.pathname }}>
        Sign in
      </Link>{' '}
      to submit.
    </>
  )
  else if (!me.emailVerified) note = 'Confirm your email address to submit.'

  return (
    <>
      <div className="tabs px-3" role="tablist">
        <button className="tab" role="tab" aria-selected={tab === 'code'} onClick={() => setTab('code')}>
          Code
        </button>
        <button className="tab" role="tab" aria-selected={tab === 'mine'} onClick={() => setTab('mine')} disabled={!me}>
          My submissions
        </button>
      </div>
      {tab === 'code' ? (
        <>
          <div className="flex items-center gap-2 border-b border-border px-3 py-2">
            <select
              className="select max-w-[260px] min-w-0 flex-1"
              value={lang}
              onChange={(e) => setLang(e.target.value)}
              aria-label="Language"
              disabled={!langs.data?.length}
            >
              {!langs.data && <option value="">{langs.isFetching ? 'Loading languages…' : 'Languages'}</option>}
              {langs.data?.map((l) => (
                <option key={l.id} value={l.id}>
                  {l.name}
                </option>
              ))}
            </select>
            <div className="flex-1" />
            <span className="hide-sm flex items-center gap-1 text-xs subtle">
              <span className="kbd">Ctrl</span>
              <span className="kbd">↵</span>
            </span>
            <button className="btn btn-primary" disabled={!canSubmit} onClick={submit}>
              {busy ? 'Submitting…' : 'Submit'}
            </button>
          </div>
          {note && <div className="notice m-3 mb-0">{note}</div>}
          <div className="min-h-[420px] flex-1 overflow-hidden">
            <CodeEditor value={source} onChange={setSource} languageName={langName} onSubmit={submit} minHeight="420px" />
          </div>
        </>
      ) : (
        <MySubmissions mine={p.mine} />
      )}
    </>
  )
}

function MySubmissions({ mine }: { mine: Props['mine'] }) {
  const q = useInfiniteQuery({
    queryKey: ['submissions', ...mine.key],
    queryFn: ({ pageParam }) => mine.fetch({ before: pageParam, limit: 20 }),
    initialPageParam: null as number | null,
    getNextPageParam: (last) => last.nextBefore,
  })
  if (q.isError) return <div className="p-3"><ErrorBox error={q.error} retry={() => q.refetch()} /></div>
  const items = q.data?.pages.flatMap((p) => p.items) ?? []
  return (
    <div className="scroll flex-1">
      {q.isPending ? (
        <div className="p-4"><Skel w="50%" /></div>
      ) : items.length === 0 ? (
        <p className="muted p-4 text-[13px]">No submissions for this problem yet.</p>
      ) : (
        <table className="tbl">
          <tbody>
            {items.map((s) => (
              <tr key={s.id}>
                <td className="mono tnum">
                  <Link to="/submissions/$id" params={{ id: String(s.id) }}>
                    #{s.id}
                  </Link>
                </td>
                <td>
                  <div className="flex flex-col items-start gap-1">
                    <VerdictBadge v={s.verdict} />
                    <VerdictFigures v={s.verdict} />
                  </div>
                </td>
                <td className="muted">{s.languageName}</td>
                <td className="muted r" title={new Date(s.createdAt).toLocaleString()}>
                  {timeAgo(s.createdAt)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {q.hasNextPage && (
        <div className="p-3">
          <button className="btn btn-sm" onClick={() => q.fetchNextPage()} disabled={q.isFetchingNextPage}>
            Load more
          </button>
        </div>
      )}
    </div>
  )
}
