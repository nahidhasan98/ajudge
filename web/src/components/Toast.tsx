import { CheckCircle2, Info, XCircle } from 'lucide-react'
import { useSyncExternalStore } from 'react'

type Kind = 'success' | 'error' | 'info'
type Item = { id: number; kind: Kind; title: string; body?: string }

let items: Item[] = []
let seq = 0
const subs = new Set<() => void>()
const emit = () => subs.forEach((s) => s())

export function toast(kind: Kind, title: string, body?: string) {
  const id = ++seq
  items = [...items, { id, kind, title, body }].slice(-4)
  emit()
  setTimeout(() => {
    items = items.filter((i) => i.id !== id)
    emit()
  }, kind === 'error' ? 8000 : 5000)
}

export function Toaster() {
  const list = useSyncExternalStore(
    (cb) => {
      subs.add(cb)
      return () => subs.delete(cb)
    },
    () => items,
  )
  return (
    <div className="toasts" role="status" aria-live="polite">
      {list.map((t) => (
        <div key={t.id} className="toast">
          <span
            className="mt-0.5"
            style={{ color: t.kind === 'success' ? 'var(--success-text)' : t.kind === 'error' ? 'var(--danger-text)' : 'var(--info-text)' }}
          >
            {t.kind === 'success' ? <CheckCircle2 size={16} /> : t.kind === 'error' ? <XCircle size={16} /> : <Info size={16} />}
          </span>
          <div className="min-w-0">
            <div className="font-medium">{t.title}</div>
            {t.body && <div className="muted text-[13px]">{t.body}</div>}
          </div>
        </div>
      ))}
    </div>
  )
}
