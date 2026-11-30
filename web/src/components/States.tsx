import { AlertTriangle, SearchX } from 'lucide-react'
import type { ReactNode } from 'react'
import { ApiError } from '../lib/api'

export function Empty({ title, children, icon }: { title: string; children?: ReactNode; icon?: ReactNode }) {
  return (
    <div className="card flex flex-col items-center gap-2 px-6 py-12 text-center">
      <span className="subtle">{icon ?? <SearchX size={22} />}</span>
      <p className="m-0 font-medium">{title}</p>
      {children && <div className="muted max-w-md text-[13px]">{children}</div>}
    </div>
  )
}

export function ErrorBox({ error, retry }: { error: unknown; retry?: () => void }) {
  const msg = error instanceof ApiError || error instanceof Error ? error.message : 'Something went wrong.'
  return (
    <div className="notice notice-warn" role="alert">
      <AlertTriangle size={16} />
      <div className="flex flex-1 flex-wrap items-center justify-between gap-2">
        <span>{msg}</span>
        {retry && (
          <button className="btn btn-sm" onClick={retry}>
            Retry
          </button>
        )}
      </div>
    </div>
  )
}

export function Skel({ w = 120, h = 12 }: { w?: number | string; h?: number }) {
  return <span className="skel inline-block" style={{ width: w, height: h }} />
}

export function SkelRows({ rows = 6, cols = 5 }: { rows?: number; cols?: number }) {
  return (
    <>
      {Array.from({ length: rows }, (_, i) => (
        <tr key={i} aria-hidden="true">
          {Array.from({ length: cols }, (_, j) => (
            <td key={j}>
              <Skel w={[60, 160, 120, 90, 70][j % 5]} />
            </td>
          ))}
        </tr>
      ))}
    </>
  )
}

export function Spinner() {
  return <span className="badge v-run nodot" style={{ background: 'none', padding: 0 }} aria-label="Loading" />
}
