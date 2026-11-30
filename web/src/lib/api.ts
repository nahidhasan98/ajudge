import type {
  Contest, ContestInput, ContestPhase, JudgeTotal, Language, LeaderboardEntry, Page, Problem, Profile, SearchResult,
  Standings, Submission, User,
} from './types'

/** An error response from the API: {"error": {"code", "message"}}. */
export class ApiError extends Error {
  status: number
  code: string
  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const init: RequestInit = { method, credentials: 'same-origin', headers: {} }
  if (body !== undefined) {
    init.body = JSON.stringify(body)
    // The server only accepts JSON writes; this is also its CSRF defence.
    ;(init.headers as Record<string, string>)['Content-Type'] = 'application/json'
  }
  let res: Response
  try {
    res = await fetch('/api/v1' + path, init)
  } catch {
    throw new ApiError(0, 'network', 'Could not reach AJudge. Check your connection.')
  }
  if (res.status === 204 || res.status === 202) return undefined as T
  const text = await res.text()
  let data: unknown = undefined
  try {
    data = text ? JSON.parse(text) : undefined
  } catch {
    /* not JSON */
  }
  if (!res.ok) {
    const e = (data as { error?: { code?: string; message?: string } } | undefined)?.error
    throw new ApiError(res.status, e?.code ?? 'error', e?.message ?? `Request failed (${res.status}).`)
  }
  return data as T
}

function qs(params: Record<string, string | number | boolean | undefined | null>): string {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== '' && v !== false) p.set(k, String(v))
  }
  const s = p.toString()
  return s ? '?' + s : ''
}

export type SubmissionQuery = {
  mine?: boolean
  user?: string
  oj?: string
  problemId?: string
  status?: string
  label?: string
  before?: number | null
  limit?: number
}

const enc = encodeURIComponent

export const api = {
  // auth
  me: () => request<User>('GET', '/auth/me'),
  login: (login: string, password: string) => request<User>('POST', '/auth/login', { login, password }),
  config: () => request<{ turnstileSiteKey: string }>('GET', '/config'),
  register: (b: { username: string; email: string; fullName: string; password: string; website: string; humanToken: string }) =>
    request<User>('POST', '/auth/register', b),
  logout: () => request<void>('POST', '/auth/logout', {}),
  verifyEmail: (token: string) => request<void>('POST', '/auth/verify-email', { token }),
  resendVerification: () => request<void>('POST', '/auth/resend-verification', {}),
  forgotPassword: (email: string) => request<void>('POST', '/auth/forgot-password', { email }),
  resetPassword: (token: string, password: string) => request<void>('POST', '/auth/reset-password', { token, password }),

  // problems
  judges: () => request<{ items: string[] }>('GET', '/judges'),
  search: (q: string, oj?: string) => request<SearchResult>('GET', '/problems' + qs({ q, oj })),
  problem: (oj: string, id: string) => request<Problem>('GET', `/problems/${enc(oj)}/${enc(id)}`),
  languages: (oj: string, id: string) =>
    request<{ items: Language[] }>('GET', `/problems/${enc(oj)}/${enc(id)}/languages`),

  // submissions
  submit: (b: { oj: string; problemId: string; languageId: string; source: string }) =>
    request<Submission>('POST', '/submissions', b),
  submissions: (q: SubmissionQuery) => request<Page<Submission>>('GET', '/submissions' + qs(q)),
  submission: (id: number) => request<Submission>('GET', `/submissions/${id}`),

  // contests
  contests: (phase: ContestPhase, limit = 20, offset = 0) =>
    request<{ items: Contest[] }>('GET', '/contests' + qs({ phase, limit, offset })),
  contest: (id: number) => request<Contest>('GET', `/contests/${id}`),
  createContest: (b: ContestInput) => request<Contest>('POST', '/contests', b),
  updateContest: (id: number, b: ContestInput) => request<Contest>('PUT', `/contests/${id}`, b),
  deleteContest: (id: number) => request<void>('DELETE', `/contests/${id}`),
  contestSubmit: (id: number, b: { label: string; languageId: string; source: string }) =>
    request<Submission>('POST', `/contests/${id}/submissions`, b),
  contestSubmissions: (id: number, q: SubmissionQuery) =>
    request<Page<Submission>>('GET', `/contests/${id}/submissions` + qs(q)),
  standings: (id: number) => request<Standings>('GET', `/contests/${id}/standings`),

  // people
  profile: (username: string, tz?: string) => request<Profile>('GET', `/users/${enc(username)}` + qs({ tz })),
  leaderboard: (oj: string | undefined, limit: number, offset: number) =>
    request<{ total: number; items: LeaderboardEntry[] }>('GET', '/leaderboard' + qs({ oj, limit, offset })),
  judgeTotals: () => request<{ items: JudgeTotal[] }>('GET', '/leaderboard/judges'),
}
