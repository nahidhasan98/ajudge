import { useEffect, useRef } from 'react'
import { useTheme } from '../lib/theme'

type TurnstileAPI = {
  render: (el: HTMLElement, opts: Record<string, unknown>) => string
  reset: (id: string) => void
  remove: (id: string) => void
}
declare global {
  interface Window {
    turnstile?: TurnstileAPI
  }
}

let loading: Promise<TurnstileAPI> | null = null
function loadTurnstile(): Promise<TurnstileAPI> {
  if (window.turnstile) return Promise.resolve(window.turnstile)
  loading ??= new Promise((resolve, reject) => {
    const s = document.createElement('script')
    s.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
    s.async = true
    s.onload = () => (window.turnstile ? resolve(window.turnstile) : reject(new Error('Turnstile did not load')))
    s.onerror = () => {
      loading = null
      reject(new Error('Turnstile did not load'))
    }
    document.head.append(s)
  })
  return loading
}

/**
 * Cloudflare's "are you human" widget. Tokens are single-use: bump
 * `resetKey` after a failed submit to get a fresh one.
 */
export function Turnstile({ siteKey, onToken, resetKey }: { siteKey: string; onToken: (t: string) => void; resetKey: number }) {
  const box = useRef<HTMLDivElement>(null)
  const id = useRef<string | null>(null)
  const cb = useRef(onToken)
  useEffect(() => {
    cb.current = onToken
  })
  const [theme] = useTheme()

  useEffect(() => {
    let cancelled = false
    loadTurnstile()
      .then((t) => {
        if (cancelled || !box.current) return
        id.current = t.render(box.current, {
          sitekey: siteKey,
          theme,
          callback: (tok: string) => cb.current(tok),
          'expired-callback': () => cb.current(''),
          'error-callback': () => cb.current(''),
        })
      })
      .catch(() => cb.current(''))
    return () => {
      cancelled = true
      if (id.current) window.turnstile?.remove(id.current)
      id.current = null
    }
  }, [siteKey, theme])

  useEffect(() => {
    if (resetKey && id.current) {
      window.turnstile?.reset(id.current)
      cb.current('')
    }
  }, [resetKey])

  return <div ref={box} className="min-h-[65px]" />
}
