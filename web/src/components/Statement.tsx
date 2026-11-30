import katex from 'katex'
import 'katex/dist/katex.min.css'
import { useLayoutEffect, useRef } from 'react'

/**
 * Renders statement HTML that the server already sanitized. The server marks
 * math as <span class="math-inline">$..$</span> / <span class="math-display">$$..$$</span>;
 * Codeforces-style $$$..$$$ in plain text is rendered too.
 */
export function Statement({ html }: { html: string }) {
  const ref = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const root = ref.current
    if (!root) return
    root.innerHTML = html
    root.querySelectorAll<HTMLElement>('.math-inline, .math-display').forEach((el) => {
      const display = el.classList.contains('math-display')
      const tex = (el.textContent ?? '').replace(/^\${1,2}|\${1,2}$/g, '')
      renderInto(el, tex, display)
    })
    renderTripleDollar(root)
    root.querySelectorAll('a').forEach((a) => {
      a.target = '_blank'
      a.rel = 'noopener noreferrer'
    })
  }, [html])
  return <div ref={ref} className="statement prose" />
}

function renderInto(el: HTMLElement, tex: string, display: boolean) {
  try {
    katex.render(tex, el, { displayMode: display, throwOnError: false, strict: 'ignore', output: 'html' })
  } catch {
    el.textContent = tex
  }
}

function renderTripleDollar(root: HTMLElement) {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
  const hits: Text[] = []
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    if (n.nodeValue?.includes('$$$') && !n.parentElement?.closest('pre, code, .katex')) hits.push(n as Text)
  }
  for (const t of hits) {
    const parts = (t.nodeValue ?? '').split(/\$\$\$([\s\S]+?)\$\$\$/)
    if (parts.length < 3) continue
    const frag = document.createDocumentFragment()
    parts.forEach((p, i) => {
      if (i % 2 === 0) {
        if (p) frag.append(p)
      } else {
        const span = document.createElement('span')
        renderInto(span, p, false)
        frag.append(span)
      }
    })
    t.replaceWith(frag)
  }
}
