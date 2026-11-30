import { useInfiniteQuery } from '@tanstack/react-query'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { SubmissionTable } from '../components/SubmissionTable'
import { api } from '../lib/api'
import { useMe } from '../lib/auth'
import { useJudges } from './Problems'

export type SubmissionsSearch = { mine?: boolean; user?: string; oj?: string; status?: string }

const statuses = ['AC', 'WA', 'TLE', 'MLE', 'RE', 'CE', 'PE', 'OLE', 'JE', 'QUEUED', 'RUNNING']

export function SubmissionsPage() {
  const s = useSearch({ strict: false }) as SubmissionsSearch
  const navigate = useNavigate()
  const me = useMe().data
  const judges = useJudges()
  const mine = !!s.mine && !!me
  const q = useInfiniteQuery({
    queryKey: ['submissions', 'all', s, mine],
    queryFn: ({ pageParam }) => api.submissions({ mine, user: mine ? undefined : s.user, oj: s.oj, status: s.status, before: pageParam }),
    initialPageParam: null as number | null,
    getNextPageParam: (last) => last.nextBefore,
  })
  const set = (patch: Partial<SubmissionsSearch>) =>
    navigate({ to: '/submissions', search: (old: SubmissionsSearch) => clean({ ...old, ...patch }) })

  return (
    <div className="wrap py-8">
      <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="h1 mb-1">Submissions</h1>
          <p className="muted m-0">
            {mine ? 'Your submissions' : s.user ? `Submissions by ${s.user}` : 'Recent submissions from everyone'}. Verdicts update live.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {me && (
            <div className="seg">
              <button aria-pressed={!mine} onClick={() => set({ mine: undefined, user: undefined })}>
                Everyone
              </button>
              <button aria-pressed={mine} onClick={() => set({ mine: true, user: undefined })}>
                Mine
              </button>
            </div>
          )}
          <select className="select" aria-label="Judge" value={s.oj ?? ''} onChange={(e) => set({ oj: e.target.value || undefined })}>
            <option value="">All judges</option>
            {judges.data?.map((j) => (
              <option key={j}>{j}</option>
            ))}
          </select>
          <select className="select" aria-label="Verdict" value={s.status ?? ''} onChange={(e) => set({ status: e.target.value || undefined })}>
            <option value="">All verdicts</option>
            {statuses.map((x) => (
              <option key={x}>{x}</option>
            ))}
          </select>
          {s.user && !mine && (
            <button className="btn btn-sm btn-ghost" onClick={() => set({ user: undefined })}>
              Clear user
            </button>
          )}
        </div>
      </div>
      <SubmissionTable q={q} me={me?.username} />
    </div>
  )
}

function clean<T extends object>(o: T): T {
  return Object.fromEntries(Object.entries(o).filter(([, v]) => v !== undefined && v !== '' && v !== false)) as T
}

