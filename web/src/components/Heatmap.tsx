import { useMemo } from 'react'

const DAY = 86_400_000

/** "2026-12-01" for the current date in a time zone. */
function todayIn(tz: string): string {
  try {
    return new Intl.DateTimeFormat('en-CA', { timeZone: tz, year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date())
  } catch {
    return new Date().toISOString().slice(0, 10)
  }
}

const level = (n: number) => (n === 0 ? '' : n === 1 ? 'l1' : n <= 3 ? 'l2' : n <= 6 ? 'l3' : 'l4')
const monthFmt = new Intl.DateTimeFormat('en', { month: 'short', timeZone: 'UTC' })
const dayFmt = new Intl.DateTimeFormat('en', { month: 'short', day: 'numeric', year: 'numeric', timeZone: 'UTC' })

/**
 * A year of activity as 53 week columns (Sunday on top), GitHub-style.
 * Dates are calendar days in `tz`, matching what the server counted.
 */
export function Heatmap({ days, tz }: { days: { day: string; count: number }[]; tz: string }) {
  const { weeks, months, total } = useMemo(() => {
    const counts = new Map(days.map((d) => [d.day, d.count]))
    const today = Date.parse(todayIn(tz) + 'T00:00:00Z')
    const end = today + (6 - new Date(today).getUTCDay()) * DAY // the Saturday of this week
    const start = end - (53 * 7 - 1) * DAY
    const weeks: { key: string; n: number; future: boolean }[][] = []
    const months: { col: number; label: string }[] = []
    let total = 0
    for (let t = start, i = 0; t <= end; t += DAY, i++) {
      const key = new Date(t).toISOString().slice(0, 10)
      const n = counts.get(key) ?? 0
      if (t <= today) total += n
      if (i % 7 === 0) {
        weeks.push([])
        const d = new Date(t)
        // label a column when a new month starts within its first week
        if (d.getUTCDate() <= 7) months.push({ col: weeks.length - 1, label: monthFmt.format(d) })
      }
      weeks[weeks.length - 1].push({ key, n, future: t > today })
    }
    return { weeks, months, total }
  }, [days, tz])

  return (
    <div>
      <div className="scroll pb-1">
        <div className="inline-flex flex-col gap-1.5">
          <div className="relative h-3 text-[10px] leading-none subtle" aria-hidden="true">
            {months.map((m) => (
              <span key={m.col} className="absolute" style={{ left: m.col * 13 }}>
                {m.label}
              </span>
            ))}
          </div>
          <div className="hm" role="img" aria-label={`${total} submission${total === 1 ? '' : 's'} in the last year`}>
            {weeks.flat().map((d) =>
              d.future ? (
                <i key={d.key} style={{ visibility: 'hidden' }} />
              ) : (
                <i
                  key={d.key}
                  className={level(d.n)}
                  title={`${d.n || 'No'} submission${d.n === 1 ? '' : 's'} on ${dayFmt.format(new Date(d.key + 'T00:00:00Z'))}`}
                />
              ),
            )}
          </div>
        </div>
      </div>
      <div className="mt-2 flex items-center justify-between text-xs subtle">
        <span>
          <span className="mono tnum text-text">{total}</span> submission{total === 1 ? '' : 's'} in the last year
        </span>
        <span className="flex items-center gap-1" aria-hidden="true">
          Less
          <span className="hm !inline-grid !grid-rows-1">
            <i />
            <i className="l1" />
            <i className="l2" />
            <i className="l3" />
            <i className="l4" />
          </span>
          More
        </span>
      </div>
    </div>
  )
}
