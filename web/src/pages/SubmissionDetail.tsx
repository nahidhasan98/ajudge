import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from '@tanstack/react-router'
import { Check, Copy } from 'lucide-react'
import { useState } from 'react'
import { CodeEditor } from '../components/CodeEditor'
import { JudgeChip } from '../components/Judge'
import { ErrorBox, Skel } from '../components/States'
import { VerdictBadge } from '../components/Verdict'
import { api } from '../lib/api'
import { dateTime } from '../lib/format'

export function SubmissionPage() {
  const { id } = useParams({ strict: false }) as { id: string }
  const sid = Number(id)
  const q = useQuery({
    queryKey: ['submission', sid],
    queryFn: () => api.submission(sid),
    // The live stream updates our own; poll as a fallback for anyone else's.
    refetchInterval: (query) => (query.state.data && !query.state.data.verdict.final ? 4000 : false),
  })
  const [copied, setCopied] = useState(false)
  if (q.isError) return <div className="wrap py-8"><ErrorBox error={q.error} retry={() => q.refetch()} /></div>
  const s = q.data
  return (
    <div className="wrap py-8">
      <nav className="mb-3 text-[13px] muted" aria-label="Breadcrumb">
        <Link to="/submissions">Submissions</Link> <span className="subtle">/</span> #{id}
      </nav>
      {!s ? (
        <Skel w={300} h={24} />
      ) : (
        <>
          <div className="mb-6 flex flex-wrap items-center gap-3">
            <h1 className="h1">Submission #{s.id}</h1>
            <VerdictBadge v={s.verdict} large />
          </div>
          <div className="card mb-6">
            <dl className="m-0 grid grid-cols-2 gap-4 p-4 text-[13px] sm:grid-cols-3 lg:grid-cols-6">
              <Item k="Problem">
                {s.contestId && s.contestLabel ? (
                  <Link to="/contests/$id/problems/$label" params={{ id: String(s.contestId), label: s.contestLabel }}>
                    {s.contestLabel}. {s.problemTitle}
                  </Link>
                ) : (
                  <Link to="/problems/$oj/$id" params={{ oj: s.oj, id: s.problemId }}>
                    {s.problemTitle || s.problemId}
                  </Link>
                )}
              </Item>
              <Item k="Judge">
                <JudgeChip oj={s.oj} /> <span className="mono muted ml-1">{s.problemId}</span>
              </Item>
              <Item k="User">
                <Link to="/users/$username" params={{ username: s.username }}>{s.username}</Link>
              </Item>
              <Item k="Language">{s.languageName}</Item>
              <Item k="Time · Memory">
                <span className="mono tnum">
                  {s.verdict.timeMs != null ? `${s.verdict.timeMs} ms` : '—'} · {s.verdict.memoryKb != null ? `${s.verdict.memoryKb} KB` : '—'}
                </span>
              </Item>
              <Item k="Submitted">{dateTime(s.createdAt)}</Item>
            </dl>
            {s.contestId && (
              <div className="border-t border-border px-4 py-2 text-[13px] muted">
                Part of <Link to="/contests/$id" params={{ id: String(s.contestId) }}>contest #{s.contestId}</Link>
              </div>
            )}
          </div>
          {s.verdict.text && !['AC', 'FROZEN', 'QUEUED'].includes(s.verdict.status) && (
            <div className="notice mb-6">
              <span className="mono text-[13px]">{s.verdict.text}</span>
            </div>
          )}
          {s.source != null ? (
            <div className="card overflow-hidden">
              <div className="card-h">
                <h2 className="card-t">Source</h2>
                <button
                  className="btn btn-sm"
                  onClick={async () => {
                    await navigator.clipboard.writeText(s.source ?? '')
                    setCopied(true)
                    setTimeout(() => setCopied(false), 1500)
                  }}
                >
                  {copied ? <Check size={14} /> : <Copy size={14} />} Copy
                </button>
              </div>
              <CodeEditor value={s.source} languageName={s.languageName} readOnly />
            </div>
          ) : (
            <p className="muted text-[13px]">Only the author can see the source code.</p>
          )}
        </>
      )}
    </div>
  )
}

function Item({ k, children }: { k: string; children: React.ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="label mb-1">{k}</dt>
      <dd className="m-0 truncate">{children}</dd>
    </div>
  )
}
