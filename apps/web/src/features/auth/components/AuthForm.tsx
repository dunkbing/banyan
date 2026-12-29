import { useId } from 'react'
import { ApiProblem } from '@banyan/api/problem'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { PasswordInput } from '@/components/ui/password-input'
import { Label } from '@/components/ui/label'
import { cn } from 'cn'

export function AuthInput({ label, value, onChange, type = 'text', required = true }: { label: string; value: string; onChange?: (value: string) => void; type?: string; required?: boolean }) {
  const id = useId()
  const props = { id, required, readOnly: !onChange, value, onChange: (event: React.ChangeEvent<HTMLInputElement>) => onChange?.(event.target.value) }
  return <div className="grid gap-1.5"><Label htmlFor={id} className={cn('gap-1 text-muted-foreground', required && onChange && "after:text-primary after:content-['*']")}>{label}</Label>{type === 'password' ? <PasswordInput {...props} /> : <Input type={type} {...props} />}</div>
}

/** The centred card every auth screen sits in, under a soft accent glow. */
export function AuthCard({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    // body hides overflow (the app shell scrolls its own panes), so a card taller than the window scrolls here.
    <main className="grid h-full place-items-center overflow-y-auto bg-background bg-muted p-6">
      <section data-slot="auth-card" className={cn('w-[min(100%,460px)] rounded-xl border bg-card p-6 shadow-lg', className)}>{children}</section>
    </main>
  )
}

export function AuthBrand() {
  return <span className="flex items-center gap-2 text-base font-semibold"><img src="/logo.svg" alt="" className="size-[22px]" />Banyan</span>
}

/** Header, the fields and actions, and an optional footer row. */
export function AuthForm({ title, description, children, error, pending, submitLabel, onSubmit, actions, footer }: { title: string; description?: string; children: React.ReactNode; error: Error | null; pending: boolean; submitLabel: string; onSubmit: () => Promise<unknown>; actions?: React.ReactNode; footer?: React.ReactNode }) {
  return (
    <AuthCard className="p-0"><form onSubmit={(event) => {
      event.preventDefault()
      // Dismiss the mobile keyboard before replacing the login form with the app.
      if (document.activeElement instanceof HTMLElement) document.activeElement.blur()
      void onSubmit().catch(() => undefined)
    }}>
      <header className="grid gap-1 px-6 pt-6 pb-5">
        <h1 className="text-xl font-semibold">{title}</h1>
        {description ? <p className="text-[0.8125rem] text-muted-foreground">{description}</p> : null}
      </header>
      <div className="grid gap-4 px-6 pb-6">
        {children}
        {error ? <p className="text-[0.8125rem] text-destructive" role="alert">{error instanceof ApiProblem ? error.detail : 'The server could not complete the request.'}</p> : null}
        <div className="grid gap-3"><Button type="submit" size="lg" disabled={pending}>{pending ? 'Please wait…' : submitLabel}</Button>{actions}</div>
      </div>
      {footer ? <div className="px-6 pb-6 text-center text-[0.8125rem] text-muted-foreground">{footer}</div> : null}
    </form></AuthCard>
  )
}
