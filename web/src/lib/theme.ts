import { useCallback, useSyncExternalStore } from 'react'

export type Theme = 'dark' | 'light'

const listeners = new Set<() => void>()

function current(): Theme {
  return document.documentElement.classList.contains('aj-light') ? 'light' : 'dark'
}

export function useTheme(): [Theme, () => void] {
  const theme = useSyncExternalStore(
    (cb) => {
      listeners.add(cb)
      return () => listeners.delete(cb)
    },
    current,
  )
  const toggle = useCallback(() => {
    const next: Theme = current() === 'dark' ? 'light' : 'dark'
    document.documentElement.className = 'aj-' + next
    try {
      localStorage.setItem('aj-theme', next)
    } catch {
      /* private mode */
    }
    listeners.forEach((l) => l())
  }, [])
  return [theme, toggle]
}
