import { Link } from '@tanstack/react-router'
import type { InfiniteData, UseInfiniteQueryResult } from '@tanstack/react-query'
import { initials, timeAgo } from '../lib/format'
import type { Page, Submission } from '../lib/types'
import { JudgeChip } from './Judge'
import { Empty, ErrorBox, SkelRows } from './States'
import { VerdictBadge } from './Verdict'

/** The shared submissions table with cursor paging ("Load more"). */
export function SubmissionTable({
  q, contest, me,
}: {
  q: UseInfiniteQueryResult<InfiniteData<Page<Submission>>>
  /** Contest view: show labels and link problems inside the contest. */
  contest?: number
  me?: string
}) {
  if (q.isError) return <ErrorBox error={q.error} retry={() => q.refetch()} />
  const items = q.data?.pages.flatMap((p) => p.items) ?? []
  if (!q.isPending && items.length === 0) return <Empty title="No submissions yet" />
  return (
    <>
      <div className="tblwrap">
        <table className="tbl">
          <thead>
            <tr>
              <th>#</th>
              <th>User</th>
              <th>Problem</th>
              <th>Verdict</th>
              <th className="r">Time</th>
              <th className="r">Memory</th>
              <th className="hide-sm">Language</th>
              <th className="r">Submitted</th>
            </tr>
          </thead>
          <tbody>
            {q.isPending ? (
              <SkelRows rows={10} cols={8} />
            ) : (
              items.map((s) => (
                <tr key={s.id} className={me && s.username === me ? 'me' : undefined}>
                  <td className="mono tnum">
                    <Link to="/submissions/$id" params={{ id: String(s.id) }}>
                      {s.id}
                    </Link>
                  </td>
                  <td>
                    <span className="inline-flex items-center gap-2">
                      <span className="avatar">{initials(s.username)}</span>
                      <Link to="/users/$username" params={{ username: s.username }} className="!text-text">
                        {s.username}
                      </Link>
                    </span>
                  </td>
                  <td className="max-w-[320px] truncate">
                    {contest && s.contestLabel ? (
                      <Link to="/contests/$id/problems/$label" params={{ id: String(contest), label: s.contestLabel }}>
                        <span className="mono mr-1.5">{s.contestLabel}</span>
                        {s.problemTitle}
                      </Link>
                    ) : (
                      <span className="inline-flex items-center gap-2">
                        <JudgeChip oj={s.oj} />
                        <Link to="/problems/$oj/$id" params={{ oj: s.oj, id: s.problemId }}>
                          {s.problemTitle || s.problemId}
                        </Link>
                      </span>
                    )}
                  </td>
                  <td>
                    <VerdictBadge v={s.verdict} compact />
                  </td>
                  <td className="mono tnum r">{s.verdict.timeMs != null ? `${s.verdict.timeMs} ms` : '—'}</td>
                  <td className="mono tnum r">{s.verdict.memoryKb != null ? `${s.verdict.memoryKb} KB` : '—'}</td>
                  <td className="muted hide-sm">{s.languageName}</td>
                  <td className="muted r" title={new Date(s.createdAt).toLocaleString()}>
                    {timeAgo(s.createdAt)}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      {q.hasNextPage && (
        <div className="mt-4 flex justify-center">
          <button className="btn" onClick={() => q.fetchNextPage()} disabled={q.isFetchingNextPage}>
            {q.isFetchingNextPage ? 'Loading…' : 'Load more'}
          </button>
        </div>
      )}
    </>
  )
}
