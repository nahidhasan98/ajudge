import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link, Outlet, useNavigate, useRouterState } from '@tanstack/react-router'
import { ChevronDown, ListChecks, LogOut, Menu, Moon, Plus, Search, Settings, Sun, User as UserIcon } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { api } from '../lib/api'
import { meKey, useMe } from '../lib/auth'
import { initials } from '../lib/format'
import { useMergeSubmission, useSubmissionStream } from '../lib/live'
import { useTheme } from '../lib/theme'
import type { Submission } from '../lib/types'
import { toast, Toaster } from './Toast'

const nav = [
  { to: '/problems', label: 'Problems' },
  { to: '/contests', label: 'Contests' },
  { to: '/submissions', label: 'Submissions' },
  { to: '/leaderboard', label: 'Leaderboard' },
] as const

export function Layout() {
  const me = useMe().data
  const merge = useMergeSubmission()
  const qc = useQueryClient()

  // One stream per signed-in tab: own verdicts update every list and page.
  useSubmissionStream(
    me ? '/api/v1/submissions/stream' : null,
    (s: Submission) => {
      merge(s)
      if (s.verdict.final) notifyVerdict(s)
    },
    () => qc.invalidateQueries({ queryKey: ['submissions'] }),
  )

  return (
    <div className="flex min-h-screen flex-col">
      <a href="#main" className="sr focus:not-sr-only">
        Skip to content
      </a>
      <Header />
      {me && !me.emailVerified && <VerifyBanner />}
      <main id="main" className="flex-1">
        <Outlet />
      </main>
      <Toaster />
    </div>
  )
}

const seen = new Set<number>()
function notifyVerdict(s: Submission) {
  if (seen.has(s.id)) return
  seen.add(s.id)
  const title = s.contestLabel ? `${s.contestLabel} · ${s.problemTitle}` : s.problemTitle || `${s.oj} ${s.problemId}`
  const figs = [s.verdict.timeMs != null && `${s.verdict.timeMs} ms`, s.verdict.memoryKb != null && `${s.verdict.memoryKb} KB`]
    .filter(Boolean)
    .join(' · ')
  if (s.verdict.status === 'AC') toast('success', `Accepted · ${title}`, figs || undefined)
  else toast('error', `${s.verdict.text || s.verdict.status} · ${title}`, figs || undefined)
}

function Header() {
  const [theme, toggle] = useTheme()
  const me = useMe()
  const [open, setOpen] = useState(false)
  const path = useRouterState({ select: (s) => s.location.pathname })
  useEffect(() => setOpen(false), [path])

  return (
    <header className="relative h-14 border-b border-border bg-surface">
      <div className="mx-auto flex h-full max-w-[1440px] items-center gap-4 px-4">
        <Link to="/" aria-label="AJudge home" className="flex flex-none items-center gap-2 !text-text !no-underline">
          <span className="mono inline-flex h-[26px] w-[26px] items-center justify-center rounded-md border border-accent text-[11px] font-semibold text-accent-text">
            AJ
          </span>
          <span className="text-[15px] font-semibold tracking-tight">AJudge</span>
        </Link>
        <nav className="hide-md flex gap-0.5" aria-label="Main">
          {nav.map((n) => (
            <Link key={n.to} to={n.to} className="navlink" activeProps={{ 'aria-current': 'page' }}>
              {n.label}
            </Link>
          ))}
        </nav>
        <div className="flex-1" />
        <HeaderSearch />
        <button className="btn btn-ghost btn-icon" onClick={toggle} aria-label={theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}>
          {theme === 'dark' ? <Sun size={16} /> : <Moon size={16} />}
        </button>
        {me.data ? (
          <AccountMenu username={me.data.username} />
        ) : me.isPending ? null : (
          <div className="hide-sm flex gap-2">
            <Link to="/login" className="btn btn-ghost">
              Sign in
            </Link>
            <Link to="/register" className="btn btn-primary">
              Create account
            </Link>
          </div>
        )}
        <button className="btn btn-ghost btn-icon only-md" aria-label="Open menu" aria-expanded={open} onClick={() => setOpen(!open)}>
          <Menu size={18} />
        </button>
      </div>
      {open && (
        <div className="pop only-md absolute top-[60px] right-3 left-3 z-20 flex flex-col gap-0.5 p-2">
          {nav.map((n) => (
            <Link key={n.to} to={n.to} className="navlink !h-11" activeProps={{ 'aria-current': 'page' }}>
              {n.label}
            </Link>
          ))}
          <hr className="sep my-1.5" />
          {me.data ? (
            <Link to="/users/$username" params={{ username: me.data.username }} className="navlink !h-11 gap-2">
              <span className="avatar">{initials(me.data.username)}</span>
              {me.data.username}
            </Link>
          ) : (
            <>
              <Link to="/login" className="navlink !h-11">
                Sign in
              </Link>
              <Link to="/register" className="navlink !h-11">
                Create account
              </Link>
            </>
          )}
        </div>
      )}
    </header>
  )
}

function HeaderSearch() {
  const navigate = useNavigate()
  const ref = useRef<HTMLInputElement>(null)
  const [q, setQ] = useState('')
  useEffect(() => {
    const k = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        ref.current?.focus()
      }
    }
    window.addEventListener('keydown', k)
    return () => window.removeEventListener('keydown', k)
  }, [])
  return (
    <form
      role="search"
      className="withicon hide-sm w-[280px]"
      onSubmit={(e) => {
        e.preventDefault()
        navigate({ to: '/problems', search: { q: q.trim() || undefined } })
        ref.current?.blur()
      }}
    >
      <Search size={14} />
      <input
        ref={ref}
        className="input !bg-bg !pr-16"
        placeholder="Search problems…"
        aria-label="Search problems"
        value={q}
        onChange={(e) => setQ(e.target.value)}
      />
      <span className="pointer-events-none absolute right-2 flex gap-[3px]">
        <span className="kbd">Ctrl</span>
        <span className="kbd">K</span>
      </span>
    </form>
  )
}

function AccountMenu({ username }: { username: string }) {
  const [open, setOpen] = useState(false)
  const qc = useQueryClient()
  const navigate = useNavigate()
  const ref = useRef<HTMLDivElement>(null)
  const logout = useMutation({
    mutationFn: api.logout,
    onSuccess: () => {
      qc.setQueryData(meKey, null)
      qc.removeQueries({ predicate: (q) => q.queryKey[0] !== 'me' })
      navigate({ to: '/' })
    },
  })
  useEffect(() => {
    if (!open) return
    const close = (e: MouseEvent) => !ref.current?.contains(e.target as Node) && setOpen(false)
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
    document.addEventListener('mousedown', close)
    document.addEventListener('keydown', esc)
    return () => {
      document.removeEventListener('mousedown', close)
      document.removeEventListener('keydown', esc)
    }
  }, [open])
  return (
    <div ref={ref} className="relative hide-sm">
      <button className="btn btn-ghost !pr-1.5 !pl-1 !text-text" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
        <span className="avatar">{initials(username)}</span>
        <span className="font-medium">{username}</span>
        <ChevronDown size={14} className="subtle" />
      </button>
      {open && (
        <div className="pop menu" role="menu" onClick={() => setOpen(false)}>
          <Link to="/users/$username" params={{ username }} role="menuitem">
            <UserIcon size={14} /> Profile
          </Link>
          <Link to="/submissions" search={{ mine: true }} role="menuitem">
            <ListChecks size={14} /> My submissions
          </Link>
          <Link to="/contests/new" role="menuitem">
            <Plus size={14} /> Create contest
          </Link>
          <Link to="/account" role="menuitem">
            <Settings size={14} /> Account
          </Link>
          <hr className="sep my-1" />
          <button role="menuitem" onClick={() => logout.mutate()}>
            <LogOut size={14} /> Sign out
          </button>
        </div>
      )}
    </div>
  )
}

function VerifyBanner() {
  const resend = useMutation({
    mutationFn: api.resendVerification,
    onSuccess: () => toast('info', 'Email sent', 'Check your inbox for the confirmation link.'),
    onError: (e) => toast('error', 'Could not send the email', e.message),
  })
  return (
    <div className="border-b border-border bg-warning-soft">
      <div className="mx-auto flex max-w-[1440px] flex-wrap items-center gap-3 px-4 py-2 text-[13px]">
        <span>Confirm your email address to submit solutions and create contests.</span>
        <button className="btn btn-sm" disabled={resend.isPending || resend.isSuccess} onClick={() => resend.mutate()}>
          {resend.isSuccess ? 'Sent' : 'Resend email'}
        </button>
      </div>
    </div>
  )
}
