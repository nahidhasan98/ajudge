import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useLayoutEffect, useRef } from 'react'
import type { Page, Submission } from './types'

type Infinite = { pages: Page<Submission>[]; pageParams: unknown[] }

/** Puts a fresh submission into every cached list and detail that holds it. */
export function useMergeSubmission() {
  const qc = useQueryClient()
  return (s: Submission) => {
    qc.setQueryData<Submission>(['submission', s.id], (old) => (old ? { ...old, ...s, source: old.source } : old))
    qc.setQueriesData<Infinite>({ queryKey: ['submissions'] }, (old) => {
      if (!old?.pages) return old
      let hit = false
      const pages = old.pages.map((p) => ({
        ...p,
        items: p.items.map((x) => {
          if (x.id !== s.id) return x
          hit = true
          return { ...x, ...s }
        }),
      }))
      return hit ? { ...old, pages } : old
    })
  }
}

/**
 * Subscribes to a Server-Sent Events stream of submissions. EventSource
 * reconnects by itself; `onReconnect` lets callers refetch what they missed.
 */
export function useSubmissionStream(url: string | null, onEvent: (s: Submission) => void, onReconnect?: () => void) {
  const cb = useRef({ onEvent, onReconnect })
  useLayoutEffect(() => {
    cb.current = { onEvent, onReconnect }
  })
  useEffect(() => {
    if (!url) return
    const es = new EventSource(url, { withCredentials: true })
    let opened = false
    es.addEventListener('submission', (e) => {
      try {
        cb.current.onEvent(JSON.parse((e as MessageEvent).data))
      } catch {
        /* ignore a malformed event */
      }
    })
    es.onopen = () => {
      if (opened) cb.current.onReconnect?.()
      opened = true
    }
    return () => es.close()
  }, [url])
}
