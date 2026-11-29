# Claude Design prompt — AJudge v2

Paste everything below the line into Claude Design. Start with the design system, then ask for one screen at a time (the "Screens" list is in priority order).

---

## Product

Design a modern web app called **AJudge** (short for "AnyJudge"): a competitive-programming practice platform. AJudge has no problems of its own. It gathers problems from many online judges (AtCoder, CodeChef, HDU, POJ, SPOJ, UVA, LightOJ, Toph, Kattis and ~35 more), shows them in one consistent place, and lets users submit solutions that AJudge forwards to the original judge. Verdicts come back live.

Users can also **create virtual contests** by picking problems from any judge, set a start time, a duration and an optional scoreboard freeze, then compete with friends on a live standings table.

**Audience:** university students and competitive programmers, many from Bangladesh. Some problem statements are in Bengali.

## Style direction

- Developer-tool aesthetic: calm, dense but readable, fast-feeling. Think modern code-hosting or IDE UIs, not a marketing site.
- **Dark mode is the default**, with a full light mode. Both must be designed.
- Neutral greys with **one accent colour** (suggest a cool blue or teal). Avoid gradients and heavy shadows; use 1px borders and subtle surface layers.
- Typography: Inter (UI), JetBrains Mono (code, IDs, time/memory numbers). A Bengali fallback font must sit nicely beside Inter.
- Rounded corners 6–8px, an 8px spacing grid, compact tables.
- Desktop first (1440px), but every screen must also work at 390px mobile width.
- The UI will be built with **React + Tailwind CSS + shadcn/ui**, so use components that map to shadcn (Button, Card, Table, Tabs, Dialog, Select, Badge, Input, Command palette, Tooltip, Toast).

## Design system (make this first)

- Colour tokens for dark and light: background, surface, surface-raised, border, text, text-muted, accent, plus states success, danger, warning, info.
- **Verdict badges**. This is the most important recurring element:
  - Accepted → green
  - Wrong Answer → red
  - Time Limit Exceeded, Memory Limit Exceeded → amber
  - Runtime Error, Compilation Error → orange or purple (distinct from WA)
  - Queueing, Running (with progress like "Running 3/12") → grey or blue, with a subtle animated state
  - Submit Failed or Judge Error → muted red outline
- Judge chip: a small judge logo placeholder with its name (e.g. "AtCoder", "Toph").
- Buttons, inputs, selects, tabs, tables, pagination, empty states, loading skeletons, toasts, dialogs.

## Screens (priority order)

1. **Problem page** (most important)
   - Left: the problem statement (title, judge chip, original problem ID and link, time, memory and source limits, statement text with headings, LaTeX-style math, sample input and output blocks each with a copy button).
   - Right (resizable split): a code editor panel with a language select, Submit button (Ctrl+Enter hint), and a "My submissions for this problem" list with verdict badges.
   - State: submit disabled with an explanation ("This judge does not allow submissions through AJudge").
   - After submitting: an inline result card that goes Queueing → Running 3/12 → Accepted (show time and memory).
2. **Search and problem set**
   - One large search box ("Search by problem name or ID across all judges").
   - Judge filter (multi-select chips), and a results table: judge, problem ID, title, and a "solved" tick if the user has solved it.
   - Show the loading state, a "some judges are unavailable right now" notice, and an empty state.
   - Add a Ctrl+K command palette for quick problem search from anywhere.
3. **Submissions**
   - A table: submission ID, user, judge and problem, verdict badge, time, memory, language, submitted-at.
   - Filters for judge, verdict and language, plus pagination.
   - Clicking a row opens a dialog with the source code (syntax highlighted, copy button) and the verdict details.
4. **Contest page**
   - Header: title, a status pill (Before start / Running / Finished), and a big countdown with a progress bar.
   - Tabs: Dashboard, Problems, Submissions, Standings.
     - **Problems:** letter (A, B, C…), title, origin judge, solved/attempted count, and my status.
     - **Standings:** rank, contestant, solved count, penalty, then one column per problem with accepted time or attempt count. The header stays fixed while scrolling, and there's a "Scoreboard frozen" banner state.
   - Before start: "Problems will be revealed when the contest starts."
5. **Create contest**
   - Title, start date and time (with the user's time zone), duration, and freeze-last-N-hours.
   - A problem picker: search any judge, add problems to an ordered list, give each a custom name, reorder by drag and drop, and remove.
6. **Contest list:** upcoming, running and past sections with title, start time, duration and author. Plus a "Create contest" button.
7. **Profile:** name, username, join date, solved and attempted counts, a small activity heatmap, verdict distribution, and the user's recent submissions.
8. **Leaderboard:** a global rank by problems solved.
9. **Auth:** login, register, forgot password, reset password, and an "email verification sent" screen. Keep them minimal and centred.
10. **Home or landing:** short value statement, the search box front and centre, a supported-judges logo grid, and recent or upcoming contests.

Also design the **app shell**: a top navigation bar with the logo, Problems, Contests, Submissions and Leaderboard links, the search trigger (Ctrl+K), a theme toggle, and a user menu.

## Constraints

- No real judge branding beyond plain text names and neutral logo placeholders.
- Accessible: WCAG AA contrast in both themes, visible focus rings, and verdict colour always paired with text.
- Realistic sample data: problem titles like "A + B Problem" or "Shortest Path Queries", users like "rahim_99", times like "15 ms", memory like "1232 KB".
