import { cpp } from '@codemirror/lang-cpp'
import { java } from '@codemirror/lang-java'
import { javascript } from '@codemirror/lang-javascript'
import { python } from '@codemirror/lang-python'
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { Prec } from '@codemirror/state'
import { tags as t } from '@lezer/highlight'
import CodeMirror, { EditorView, keymap, type Extension } from '@uiw/react-codemirror'
import { useMemo } from 'react'

// Colours come from the design tokens, so the editor follows the theme.
const highlight = HighlightStyle.define([
  { tag: [t.keyword, t.controlKeyword, t.operatorKeyword, t.modifier], color: 'var(--c-kw)' },
  { tag: [t.typeName, t.className, t.standard(t.typeName)], color: 'var(--c-ty)' },
  { tag: [t.number, t.bool, t.null, t.atom], color: 'var(--c-nu)' },
  { tag: [t.string, t.special(t.string), t.character], color: 'var(--c-st)' },
  { tag: [t.comment, t.lineComment, t.blockComment], color: 'var(--c-co)', fontStyle: 'italic' },
  { tag: [t.function(t.variableName), t.function(t.propertyName)], color: 'var(--c-fn)' },
  { tag: [t.processingInstruction, t.meta], color: 'var(--c-pp)' },
])

/** Picks a grammar from a judge's language name ("GNU C++17", "Python 3", ...). */
export function grammarFor(languageName: string): Extension[] {
  const n = languageName.toLowerCase()
  if (/c\+\+|g\+\+|cpp|clang|\bc\b|gcc|msvc/.test(n)) return [cpp()]
  if (/python|pypy/.test(n)) return [python()]
  if (/java(?!script)|kotlin|scala/.test(n)) return [java()]
  if (/javascript|node|typescript|\bjs\b/.test(n)) return [javascript({ typescript: /typescript/.test(n) })]
  if (/c#|csharp|mono|\.net/.test(n)) return [java()]
  return []
}

export function CodeEditor({
  value, onChange, languageName, onSubmit, readOnly, minHeight,
}: {
  value: string
  onChange?: (v: string) => void
  languageName: string
  onSubmit?: () => void
  readOnly?: boolean
  minHeight?: string
}) {
  const extensions = useMemo(
    () => [
      ...grammarFor(languageName),
      syntaxHighlighting(highlight),
      EditorView.lineWrapping,
      EditorView.contentAttributes.of({ 'aria-label': 'Source code' }),
      // Highest precedence: the default keymap binds Mod-Enter to a blank line.
      Prec.highest(keymap.of(onSubmit ? [{ key: 'Mod-Enter', run: () => (onSubmit(), true) }] : [])),
    ],
    [languageName, onSubmit],
  )
  return (
    <div className="editor h-full min-h-0">
      <CodeMirror
        value={value}
        onChange={onChange}
        extensions={extensions}
        theme="none"
        readOnly={readOnly}
        editable={!readOnly}
        height="100%"
        minHeight={minHeight}
        basicSetup={{ highlightActiveLine: !readOnly, foldGutter: false, autocompletion: false, searchKeymap: true }}
      />
    </div>
  )
}
