// JSON shapes of the AJudge v2 API (see docs/v2-backend.md).

export type User = {
  id: number
  username: string
  email: string
  fullName: string
  emailVerified: boolean
  createdAt: string
}

export type ProblemSummary = { oj: string; id: string; title: string }
export type SearchResult = { items: ProblemSummary[]; unavailable: string[] }

export type Problem = {
  oj: string
  id: string
  title: string
  originUrl: string
  limits: { time: string; memory: string; source: string }
  sections: { title: string; html: string }[]
  samples: { input: string; output: string }[]
  submitAllowed: boolean
}

export type Language = { id: string; name: string }

export type VerdictStatus =
  | 'QUEUED' | 'RUNNING' | 'AC' | 'WA' | 'TLE' | 'MLE' | 'OLE' | 'RE' | 'CE' | 'PE' | 'JE' | 'OTHER' | 'FROZEN'

export type Verdict = {
  status: VerdictStatus
  text: string
  final: boolean
  progress: { done: number; total: number } | null
  timeMs: number | null
  memoryKb: number | null
}

export type Submission = {
  id: number
  username: string
  oj: string
  problemId: string
  problemTitle: string
  languageId: string
  languageName: string
  verdict: Verdict
  createdAt: string
  contestId?: number
  contestLabel?: string
  source?: string
}

export type Page<T> = { items: T[]; nextBefore: number | null }

export type ContestPhase = 'upcoming' | 'running' | 'ended'

export type ContestProblem = { label: string; oj: string; problemId: string; title: string }

export type Contest = {
  id: number
  title: string
  description: string
  owner: string
  startsAt: string
  endsAt: string
  freezeAt: string | null
  durationMinutes: number
  phase: ContestPhase
  problemsHidden: boolean
  problems?: ContestProblem[]
}

export type ContestInput = {
  title: string
  description: string
  startsAt: string
  durationMinutes: number
  freezeMinutes: number
  problems: { oj: string; problemId: string }[]
}

export type StandingCell = {
  label: string
  solved: boolean
  first: boolean
  tries: number
  pending: number
  solvedAt: number | null
}

export type Standings = {
  contest: Contest
  frozen: boolean
  problems: { label: string; title: string; solved: number; tried: number }[]
  rows: { rank: number; username: string; solved: number; penalty: number; cells: StandingCell[] }[]
}

export type Profile = {
  username: string
  fullName: string
  joinedAt: string
  rank: number | null
  solved: number
  tried: number
  submissions: number
  accepted: number
  verdicts: Record<string, number>
  judges: { oj: string; solved: number }[]
  activity: { day: string; count: number }[]
  timeZone: string
}

export type LeaderboardEntry = { rank: number; username: string; fullName: string; solved: number }
export type JudgeTotal = { oj: string; problems: number; users: number }
