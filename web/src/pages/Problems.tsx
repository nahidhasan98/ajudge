import { useQuery } from '@tanstack/react-query'
import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { Search } from 'lucide-react'
import { useEffect, useState } from 'react'
import { JudgeChip, JudgeLogo } from '../components/Judge'
import { Empty, ErrorBox, SkelRows } from '../components/States'
import { api } from '../lib/api'

export type ProblemsSearch = { q?: string; oj?: string }

export function useJudges() {
  return useQuery({ queryKey: ['judges'], queryFn: api.judges, staleTime: 60 * 60_000, select: (d) => d.items })
}

export function ProblemsPage() {
  const { q = '', oj = '' } = useSearch({ strict: false }) as ProblemsSearch
  const navigate = useNavigate()
  const [text, setText] = useState(q)
  useEffect(() => setText(q), [q])
  const judges = useJudges()
  const res = useQuery({
    queryKey: ['search', q, oj],
    queryFn: () => api.search(q, oj || undefined),
    enabled: q.trim() !== '',
    staleTime: 5 * 60_000,
  })
  const go = (next: ProblemsSearch) =>
    navigate({ to: '/problems', search: { q: (next.q ?? q) || undefined, oj: (next.oj ?? oj) || undefined } })

  return (
    <div className="wrap py-8">
      <h1 className="h1 mb-1">Problems</h1>
      <p className="muted mt-0 mb-6">Search every supported judge at once, or open a problem by its ID.</p>
      <form
        role="search"
        className="mb-4 flex gap-2"
        onSubmit={(e) => {
          e.preventDefault()
          go({ q: text.trim() })
        }}
      >
        <div className="withicon flex-1">
          <Search size={14} />
          <input className="input !h-10" placeholder="Title or problem ID, e.g. 1000 or shortest path" value={text} onChange={(e) => setText(e.target.value)} aria-label="Search problems" autoFocus />
        </div>
        <button className="btn btn-primary btn-lg">Search</button>
      </form>
      {judges.data && judges.data.length > 0 && (
        <div className="mb-6 flex flex-wrap gap-2" aria-label="Filter by judge">
          <button type="button" className="fchip !pl-2.5" aria-pressed={!oj} onClick={() => go({ oj: '' })}>
            All judges
          </button>
          {judges.data.map((j) => (
            <button key={j} type="button" className="fchip" aria-pressed={oj === j} onClick={() => go({ oj: oj === j ? '' : j })}>
              <JudgeLogo oj={j} />
              {j}
            </button>
          ))}
        </div>
      )}

      {!q ? (
        <Empty title="Start with a search" icon={<Search size={22} />}>
          Type part of a title, or a problem ID like <span className="mono">1000</span>. Pick a judge above to search just that one.
        </Empty>
      ) : res.isError ? (
        <ErrorBox error={res.error} retry={() => res.refetch()} />
      ) : (
        <>
          {res.data && res.data.unavailable.length > 0 && (
            <div className="notice notice-warn mb-4">
              <span>Not searched right now: {res.data.unavailable.join(', ')}. Those judges did not answer in time.</span>
            </div>
          )}
          {res.data && res.data.items.length === 0 ? (
            <Empty title={`No problems match “${q}”`}>Try fewer words, a problem ID, or clear the judge filter.</Empty>
          ) : (
            <div className="tblwrap">
              <table className="tbl">
                <thead>
                  <tr>
                    <th style={{ width: 140 }}>Judge</th>
                    <th style={{ width: 140 }}>ID</th>
                    <th>Title</th>
                  </tr>
                </thead>
                <tbody>
                  {res.isPending ? (
                    <SkelRows rows={8} cols={3} />
                  ) : (
                    res.data.items.map((p) => (
                      <tr key={p.oj + '/' + p.id}>
                        <td>
                          <JudgeChip oj={p.oj} />
                        </td>
                        <td className="mono tnum">{p.id}</td>
                        <td className="max-w-0 truncate" style={{ whiteSpace: 'nowrap' }}>
                          <Link to="/problems/$oj/$id" params={{ oj: p.oj, id: p.id }}>
                            {p.title || p.id}
                          </Link>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}
    </div>
  )
}
