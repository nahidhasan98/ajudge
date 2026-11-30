import { useEffect, useRef, type ReactNode } from 'react'

/** Small modal confirm dialog. Escape and the overlay cancel. */
export function Confirm({
  title, children, confirm, danger, busy, onConfirm, onCancel,
}: {
  title: string
  children?: ReactNode
  confirm: string
  danger?: boolean
  busy?: boolean
  onConfirm: () => void
  onCancel: () => void
}) {
  const ref = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    ref.current?.focus()
    const k = (e: KeyboardEvent) => e.key === 'Escape' && onCancel()
    window.addEventListener('keydown', k)
    return () => window.removeEventListener('keydown', k)
  }, [onCancel])
  return (
    <div className="dialog-wrap" role="dialog" aria-modal="true" aria-labelledby="dlg-t">
      <div className="overlay fixed" onClick={onCancel} />
      <div className="dialog relative w-full max-w-sm p-5">
        <h2 id="dlg-t" className="h2 mb-2 text-base">
          {title}
        </h2>
        {children && <div className="muted mb-5 text-[13px]">{children}</div>}
        <div className="flex justify-end gap-2">
          <button className="btn btn-ghost" onClick={onCancel}>
            Cancel
          </button>
          <button ref={ref} className={`btn ${danger ? 'btn-danger' : 'btn-primary'}`} disabled={busy} onClick={onConfirm}>
            {confirm}
          </button>
        </div>
      </div>
    </div>
  )
}
