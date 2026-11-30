import { useQuery } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { Search } from 'lucide-react'
import { useState } from 'react'
import { JudgeLogo } from '../components/Judge'
import { api } from '../lib/api'
import { useMe } from '../lib/auth'
import { dateTime } from '../lib/format'
import type { ContestPhase } from '../lib/types'
import { PhasePill } from './Contests'
import { useJudges } from './Problems'

export function HomePage() {
  const navigate = useNavigate()
  const me = useMe().data
  const judges = useJudges()
  const [q, setQ] = useState('')
  return (
    <div className="wrap py-14">
      <section className="mx-auto max-w-2xl text-center">
        <h1 className="m-0 text-[36px] leading-[1.15] font-semibold tracking-[-0.02em]">Practice on every judge</h1>
        <p className="muted mx-auto mt-3 mb-8 max-w-lg text-[15px]">
          Read problems from many online judges, submit from one editor, follow verdicts live, and run your own ICPC-style contests.
        </p>
        <form
          role="search"
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            if (q.trim()) navigate({ to: '/problems', search: { q: q.trim() } })
          }}
        >
          <div className="withicon flex-1">
            <Search size={14} />
            <input className="input !h-10" placeholder="Search problems by title or ID" value={q} onChange={(e) => setQ(e.target.value)} aria-label="Search problems" />
          </div>
          <button className="btn btn-primary btn-lg">Search</button>
        </form>
        {judges.data && (
          <div className="mt-5 flex flex-wrap justify-center gap-2">
            {judges.data.map((j) => (
              <Link key={j} to="/problems" search={{ oj: j }} className="jchip !no-underline">
                <JudgeLogo oj={j} /> {j}
              </Link>
            ))}
          </div>
        )}
        {!me && (
          <p className="muted mt-6 text-[13px]">
            <Link to="/register">Create a free account</Link> to submit and to make contests.
          </p>
        )}
      </section>
      <div className="mx-auto mt-14 grid max-w-4xl grid-cols-1 gap-6 md:grid-cols-2">
        <ContestCard phase="running" title="Running now" />
        <ContestCard phase="upcoming" title="Coming up" />
      </div>
    </div>
  )
}

function ContestCard({ phase, title }: { phase: ContestPhase; title: string }) {
  const q = useQuery({ queryKey: ['contests', phase, 'home'], queryFn: () => api.contests(phase, 5), select: (d) => d.items })
  return (
    <div className="card">
      <div className="card-h">
        <h2 className="card-t">{title}</h2>
        <Link to="/contests" search={{ phase }} className="text-xs">
          All
        </Link>
      </div>
      {q.data && q.data.length === 0 ? (
        <p className="muted m-0 p-4 text-[13px]">Nothing here right now.</p>
      ) : (
        <ul className="m-0 list-none p-0">
          {q.data?.map((c) => (
            <li key={c.id} className="flex items-center justify-between gap-3 border-b border-border px-4 py-3 last:border-b-0">
              <div className="min-w-0">
                <Link to="/contests/$id" params={{ id: String(c.id) }} className="block truncate font-medium">
                  {c.title}
                </Link>
                <span className="text-xs subtle">{dateTime(c.startsAt)}</span>
              </div>
              <PhasePill c={c} />
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

export function NotFoundPage() {
  return (
    <div className="wrap py-20 text-center">
      <p className="mono muted m-0 text-sm">404</p>
      <h1 className="h1 mt-2 mb-4">This page does not exist</h1>
      <Link to="/" className="btn">
        Go home
      </Link>
    </div>
  )
}
