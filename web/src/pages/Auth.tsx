import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { toast } from '../components/Toast'
import { Turnstile } from '../components/Turnstile'
import { api, ApiError } from '../lib/api'
import { meKey, useMe } from '../lib/auth'

function AuthCard({ title, sub, children }: { title: string; sub?: ReactNode; children: ReactNode }) {
  return (
    <div className="mx-auto w-full max-w-sm px-4 py-16">
      <h1 className="h1 mb-1">{title}</h1>
      {sub && <p className="muted mt-0 mb-6 text-[13px]">{sub}</p>}
      <div className="card p-5">{children}</div>
    </div>
  )
}

function Field({ label, help, error, ...p }: { label: string; help?: string; error?: string } & React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <label className="field">
      <span className="label">{label}</span>
      <input className={`input ${error ? 'is-error' : ''}`} {...p} />
      {error ? <span className="err">{error}</span> : help && <span className="help">{help}</span>}
    </label>
  )
}

function FormError({ error }: { error: unknown }) {
  if (!error) return null
  return (
    <p className="err m-0" role="alert">
      {error instanceof Error ? error.message : 'Something went wrong.'}
    </p>
  )
}

export function LoginPage() {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const { redirect } = useSearch({ strict: false }) as { redirect?: string }
  const [login, setLogin] = useState('')
  const [password, setPassword] = useState('')
  const m = useMutation({
    mutationFn: () => api.login(login.trim(), password),
    onSuccess: (u) => {
      qc.setQueryData(meKey, u)
      navigate({ to: redirect && redirect.startsWith('/') ? redirect : '/' })
    },
  })
  return (
    <AuthCard title="Sign in" sub={<>New here? <Link to="/register">Create an account</Link></>}>
      <form className="flex flex-col gap-4" onSubmit={(e: FormEvent) => (e.preventDefault(), m.mutate())}>
        <Field label="Username or email" autoComplete="username" required value={login} onChange={(e) => setLogin(e.target.value)} autoFocus />
        <Field label="Password" type="password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} />
        <FormError error={m.error} />
        <button className="btn btn-primary btn-lg" disabled={m.isPending}>
          {m.isPending ? 'Signing in…' : 'Sign in'}
        </button>
        <Link to="/forgot-password" className="text-center text-[13px]">
          Forgot your password?
        </Link>
      </form>
    </AuthCard>
  )
}

export function RegisterPage() {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [f, setF] = useState({ username: '', email: '', fullName: '', password: '', website: '' })
  const set = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement>) => setF({ ...f, [k]: e.target.value })
  const cfg = useQuery({ queryKey: ['config'], queryFn: api.config, staleTime: Infinity })
  const siteKey = cfg.data?.turnstileSiteKey ?? ''
  const [humanToken, setHumanToken] = useState('')
  const [resetKey, setResetKey] = useState(0)
  const m = useMutation({
    mutationFn: () =>
      api.register({ ...f, username: f.username.trim(), email: f.email.trim(), fullName: f.fullName.trim(), humanToken }),
    onError: () => siteKey && setResetKey((k) => k + 1), // tokens are single-use
    onSuccess: (u) => {
      qc.setQueryData(meKey, u)
      toast('info', 'Welcome to AJudge', 'We sent you an email to confirm your address.')
      navigate({ to: '/problems' })
    },
  })
  return (
    <AuthCard title="Create an account" sub={<>Already have one? <Link to="/login">Sign in</Link></>}>
      <form className="flex flex-col gap-4" onSubmit={(e) => (e.preventDefault(), m.mutate())}>
        <Field label="Username" autoComplete="username" required value={f.username} onChange={set('username')} help="Letters, digits, dot, dash or underscore." autoFocus />
        <Field label="Full name" autoComplete="name" required value={f.fullName} onChange={set('fullName')} />
        <Field label="Email" type="email" autoComplete="email" required value={f.email} onChange={set('email')} />
        <Field label="Password" type="password" autoComplete="new-password" required minLength={8} value={f.password} onChange={set('password')} help="At least 8 characters." />
        {/* Honeypot: hidden from people and screen readers; bots fill it in. */}
        <div aria-hidden="true" style={{ position: 'absolute', left: '-10000px', width: 1, height: 1, overflow: 'hidden' }}>
          <label>
            Website
            <input type="text" name="website" tabIndex={-1} autoComplete="off" value={f.website} onChange={set('website')} />
          </label>
        </div>
        {siteKey && <Turnstile siteKey={siteKey} onToken={setHumanToken} resetKey={resetKey} />}
        <FormError error={m.error} />
        <button className="btn btn-primary btn-lg" disabled={m.isPending || (!!siteKey && !humanToken)}>
          {m.isPending ? 'Creating…' : 'Create account'}
        </button>
      </form>
    </AuthCard>
  )
}

export function VerifyEmailPage() {
  const { token } = useSearch({ strict: false }) as { token?: string }
  const qc = useQueryClient()
  const m = useMutation({
    mutationFn: () => api.verifyEmail(token ?? ''),
    onSuccess: () => qc.invalidateQueries({ queryKey: meKey }),
  })
  const once = useRef(false)
  useEffect(() => {
    if (token && !once.current) {
      once.current = true
      m.mutate()
    }
  }, [token, m])
  return (
    <AuthCard title="Confirm email">
      {!token ? (
        <p className="m-0">This link has no token. Open the link from the email again.</p>
      ) : m.isSuccess ? (
        <div className="flex flex-col gap-4">
          <p className="m-0">Your email address is confirmed. You can now submit solutions and create contests.</p>
          <Link to="/problems" className="btn btn-primary">
            Find a problem
          </Link>
        </div>
      ) : m.isError ? (
        <FormError error={m.error} />
      ) : (
        <p className="muted m-0">Confirming…</p>
      )}
    </AuthCard>
  )
}

export function ForgotPasswordPage() {
  const [email, setEmail] = useState('')
  const m = useMutation({ mutationFn: () => api.forgotPassword(email.trim()) })
  return (
    <AuthCard title="Reset password" sub="We will email you a link to choose a new password.">
      {m.isSuccess ? (
        <p className="m-0">If an account uses {email.trim()}, an email is on its way. The link works for one hour.</p>
      ) : (
        <form className="flex flex-col gap-4" onSubmit={(e) => (e.preventDefault(), m.mutate())}>
          <Field label="Email" type="email" autoComplete="email" required value={email} onChange={(e) => setEmail(e.target.value)} autoFocus />
          <FormError error={m.error} />
          <button className="btn btn-primary btn-lg" disabled={m.isPending}>
            Send link
          </button>
        </form>
      )}
    </AuthCard>
  )
}

export function ResetPasswordPage() {
  const { token } = useSearch({ strict: false }) as { token?: string }
  const navigate = useNavigate()
  const [pw, setPw] = useState('')
  const m = useMutation({
    mutationFn: () => api.resetPassword(token ?? '', pw),
    onSuccess: () => {
      toast('success', 'Password changed', 'Sign in with your new password.')
      navigate({ to: '/login' })
    },
  })
  return (
    <AuthCard title="Choose a new password">
      <form className="flex flex-col gap-4" onSubmit={(e) => (e.preventDefault(), m.mutate())}>
        <Field label="New password" type="password" autoComplete="new-password" required minLength={8} value={pw} onChange={(e) => setPw(e.target.value)} autoFocus />
        <FormError error={m.error} />
        <button className="btn btn-primary btn-lg" disabled={m.isPending || !token}>
          Save password
        </button>
      </form>
    </AuthCard>
  )
}

export function AccountPage() {
  const me = useMe()
  const u = me.data
  if (me.isPending) return null
  if (!u) return <RequireSignIn />
  return (
    <div className="wrap py-8">
      <h1 className="h1 mb-6">Account</h1>
      <div className="card max-w-lg">
        <dl className="m-0 grid grid-cols-[140px_1fr] gap-y-3 p-5 text-[13px]">
          <dt className="muted">Username</dt>
          <dd className="m-0 font-medium">{u.username}</dd>
          <dt className="muted">Full name</dt>
          <dd className="m-0">{u.fullName}</dd>
          <dt className="muted">Email</dt>
          <dd className="m-0">
            {u.email}{' '}
            {u.emailVerified ? <span className="badge v-ac ml-2">Confirmed</span> : <span className="badge v-tle ml-2">Not confirmed</span>}
          </dd>
          <dt className="muted">Joined</dt>
          <dd className="m-0">{new Date(u.createdAt).toLocaleDateString()}</dd>
        </dl>
      </div>
    </div>
  )
}

export function RequireSignIn({ what = 'see this page' }: { what?: string }) {
  const path = typeof window !== 'undefined' ? window.location.pathname + window.location.search : '/'
  return (
    <div className="wrap py-16">
      <div className="card mx-auto flex max-w-md flex-col items-center gap-3 p-8 text-center">
        <p className="m-0 font-medium">Sign in to {what}.</p>
        <Link to="/login" search={{ redirect: path }} className="btn btn-primary">
          Sign in
        </Link>
      </div>
    </div>
  )
}

export function isAuthError(e: unknown) {
  return e instanceof ApiError && e.status === 401
}
