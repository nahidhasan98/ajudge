import { Link, useParams } from '@tanstack/react-router'
import { Empty } from '../components/States'
import { ProblemWorkspace } from '../components/Workspace'
import { api } from '../lib/api'
import { phaseAt } from '../lib/format'
import { useNow } from '../lib/useNow'
import { useContest, useContestId } from './Contest'

export function ContestProblemPage() {
  const id = useContestId()
  const { label } = useParams({ strict: false }) as { label: string }
  const q = useContest(id)
  const now = useNow()
  const c = q.data
  if (!c) return null
  const p = c.problems?.find((x) => x.label.toUpperCase() === label.toUpperCase())
  if (!p)
    return (
      <div className="wrap py-8">
        <Empty title={c.problemsHidden ? 'The contest has not started yet' : `No problem ${label}`}>
          <Link to="/contests/$id" params={{ id: String(id) }}>Back to the contest</Link>
        </Empty>
      </div>
    )
  const ph = phaseAt(c, now)
  return (
    <ProblemWorkspace
      key={p.label}
      oj={p.oj}
      id={p.problemId}
      label={p.label}
      top={
        <div className="mb-4 flex flex-wrap gap-1">
          {c.problems!.map((x) => (
            <Link
              key={x.label}
              to="/contests/$id/problems/$label"
              params={{ id: String(id), label: x.label }}
              className="btn btn-sm mono !w-8 !px-0"
              aria-current={x.label === p.label ? 'page' : undefined}
              style={x.label === p.label ? { borderColor: 'var(--accent)', color: 'var(--accent-text)' } : undefined}
            >
              {x.label}
            </Link>
          ))}
        </div>
      }
      blocked={ph === 'upcoming' ? 'The contest has not started.' : ph === 'ended' ? 'The contest is over. You can still practise this problem from the problem page.' : undefined}
      submit={(languageId, source) => api.contestSubmit(id, { label: p.label, languageId, source })}
      mine={{ key: ['contest', id, 'mine', p.label], fetch: (q) => api.contestSubmissions(id, { ...q, mine: true, label: p.label }) }}
    />
  )
}

