import { createRootRoute, createRoute, createRouter, lazyRouteComponent } from '@tanstack/react-router'
import { Layout } from './components/Layout'
import { AccountPage, ForgotPasswordPage, LoginPage, RegisterPage, ResetPasswordPage, VerifyEmailPage } from './pages/Auth'
import { ContestLayout, ContestOverview, ContestSubmissionsPage, StandingsPage } from './pages/Contest'
import { EditContestPage, NewContestPage } from './pages/ContestForm'
import { ContestsPage } from './pages/Contests'
import { HomePage, NotFoundPage } from './pages/Home'
import { LeaderboardPage, type LeaderboardSearch } from './pages/Leaderboard'
import { ProfilePage } from './pages/Profile'
import { ProblemsPage, type ProblemsSearch } from './pages/Problems'
import { SubmissionsPage, type SubmissionsSearch } from './pages/Submissions'
import type { ContestPhase } from './lib/types'

// The editor and KaTeX are big; load them only on pages that need them.
const ProblemPage = lazyRouteComponent(() => import('./pages/Problem'), 'ProblemPage')
const ContestProblemPage = lazyRouteComponent(() => import('./pages/ContestProblem'), 'ContestProblemPage')
const SubmissionPage = lazyRouteComponent(() => import('./pages/SubmissionDetail'), 'SubmissionPage')

const str = (v: unknown) => (typeof v === 'number' ? String(v) : typeof v === 'string' && v !== '' ? v : undefined)

const root = createRootRoute({ component: Layout, notFoundComponent: NotFoundPage })

const home = createRoute({ getParentRoute: () => root, path: '/', component: HomePage })

const problems = createRoute({
  getParentRoute: () => root,
  path: '/problems',
  component: ProblemsPage,
  validateSearch: (s): ProblemsSearch => ({ q: str(s.q), oj: str(s.oj) }),
})
const problem = createRoute({ getParentRoute: () => root, path: '/problems/$oj/$id', component: ProblemPage })

const submissions = createRoute({
  getParentRoute: () => root,
  path: '/submissions',
  component: SubmissionsPage,
  validateSearch: (s): SubmissionsSearch => ({
    mine: s.mine === true || s.mine === 'true' ? true : undefined,
    user: str(s.user),
    oj: str(s.oj),
    status: str(s.status),
  }),
})
const submission = createRoute({ getParentRoute: () => root, path: '/submissions/$id', component: SubmissionPage })

const contests = createRoute({
  getParentRoute: () => root,
  path: '/contests',
  component: ContestsPage,
  validateSearch: (s): { phase?: ContestPhase; page?: number } => ({
    phase: s.phase === 'upcoming' || s.phase === 'ended' || s.phase === 'running' ? s.phase : undefined,
    page: Number(s.page) > 1 ? Math.floor(Number(s.page)) : undefined,
  }),
})
const newContest = createRoute({ getParentRoute: () => root, path: '/contests/new', component: NewContestPage })
const editContest = createRoute({ getParentRoute: () => root, path: '/contests/$id/edit', component: EditContestPage })
const contest = createRoute({ getParentRoute: () => root, path: '/contests/$id', component: ContestLayout })
const contestIndex = createRoute({ getParentRoute: () => contest, path: '/', component: ContestOverview })
const contestProblem = createRoute({ getParentRoute: () => contest, path: '/problems/$label', component: ContestProblemPage })
const contestSubs = createRoute({ getParentRoute: () => contest, path: '/submissions', component: ContestSubmissionsPage })
const standings = createRoute({ getParentRoute: () => contest, path: '/standings', component: StandingsPage })

const redirectSearch = { validateSearch: (s: Record<string, unknown>): { redirect?: string } => ({ redirect: str(s.redirect) }) }
const tokenSearch = { validateSearch: (s: Record<string, unknown>): { token?: string } => ({ token: str(s.token) }) }

const login = createRoute({ getParentRoute: () => root, path: '/login', component: LoginPage, ...redirectSearch })
const register = createRoute({ getParentRoute: () => root, path: '/register', component: RegisterPage })
const verify = createRoute({ getParentRoute: () => root, path: '/verify-email', component: VerifyEmailPage, ...tokenSearch })
const forgot = createRoute({ getParentRoute: () => root, path: '/forgot-password', component: ForgotPasswordPage })
const reset = createRoute({ getParentRoute: () => root, path: '/reset-password', component: ResetPasswordPage, ...tokenSearch })
const profile = createRoute({ getParentRoute: () => root, path: '/users/$username', component: ProfilePage })
const leaderboard = createRoute({
  getParentRoute: () => root,
  path: '/leaderboard',
  component: LeaderboardPage,
  validateSearch: (s): LeaderboardSearch => ({ oj: str(s.oj), page: Number(s.page) > 1 ? Math.floor(Number(s.page)) : undefined }),
})
const account = createRoute({ getParentRoute: () => root, path: '/account', component: AccountPage })

const tree = root.addChildren([
  home, problems, problem, submissions, submission,
  contests, newContest, editContest, contest.addChildren([contestIndex, contestProblem, contestSubs, standings]),
  profile, leaderboard, login, register, verify, forgot, reset, account,
])

// Plain query strings (?q=1000), not JSON-encoded values; each route's
// validateSearch turns them into typed values.
const parseSearch = (s: string) => Object.fromEntries(new URLSearchParams(s))
const stringifySearch = (o: Record<string, unknown>) => {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(o)) if (v !== undefined && v !== null && v !== '') p.set(k, String(v))
  const q = p.toString()
  return q ? '?' + q : ''
}

export const router = createRouter({
  routeTree: tree,
  defaultPreload: 'intent',
  scrollRestoration: true,
  parseSearch,
  stringifySearch,
})

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router
  }
}
