import { Link, useParams } from '@tanstack/react-router'
import { ProblemWorkspace } from '../components/Workspace'
import { api } from '../lib/api'

export function ProblemPage() {
  const { oj, id } = useParams({ strict: false }) as { oj: string; id: string }
  return (
    <ProblemWorkspace
      key={oj + '/' + id}
      oj={oj}
      id={id}
      top={
        <nav className="mb-3 text-[13px] muted" aria-label="Breadcrumb">
          <Link to="/problems">Problems</Link> <span className="subtle">/</span> {oj}
        </nav>
      }
      submit={(languageId, source) => api.submit({ oj, problemId: id, languageId, source })}
      mine={{ key: ['mine', oj, id], fetch: (q) => api.submissions({ ...q, mine: true, oj, problemId: id }) }}
    />
  )
}
