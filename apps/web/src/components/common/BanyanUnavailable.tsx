import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'

/** The logo as a loader: the lines of its message fade in and out. */
export function BanyanLoader() {
  return (
    <svg data-slot="banyan-loader" viewBox="0 0 48 48" aria-hidden="true" className="size-14">
      <path fill="#8839ef" d="M9 5h30a6 6 0 0 1 6 6v20a6 6 0 0 1-6 6H22l-9 8v-8H9a6 6 0 0 1-6-6V11a6 6 0 0 1 6-6z" />
      <path stroke="#fff" strokeWidth="5" strokeLinecap="round" d="M14 16.5h20M14 25.5h11" className="animate-pulse motion-reduce:animate-none" />
    </svg>
  )
}

interface BanyanUnavailableProps {
  detail: string
  onRetry: () => void
  /** Over the app, which stays mounted below with its state. Without it the screen is the page. */
  overlay?: boolean
}

/** The full screen for "Banyan cannot reach the server": the loader, why, and Retry. */
export function BanyanUnavailable({ detail, onRetry, overlay = false }: BanyanUnavailableProps) {
  const [retrying, setRetrying] = useState(false)

  // Retry has no answer of its own (the screen goes away when the connection is back): the button rests a moment.
  useEffect(() => {
    if (!retrying) return
    const timer = setTimeout(() => setRetrying(false), 4000)
    return () => clearTimeout(timer)
  }, [retrying])

  return (
    <main
      data-slot="banyan-unavailable"
      data-overlay={overlay ? '' : undefined}
      className="grid min-h-full place-items-center bg-background p-6 duration-200 animate-in fade-in data-overlay:fixed data-overlay:inset-0 data-overlay:z-100"
    >
      <div role="alert" className="flex max-w-sm flex-col items-center gap-4 text-center">
        <BanyanLoader />
        <div className="flex flex-col gap-1.5">
          <h1 className="text-lg font-semibold">Banyan is unavailable</h1>
          <p className="text-sm leading-[1.6] text-muted-foreground">{detail}</p>
        </div>
        <Button
          autoFocus
          disabled={retrying}
          onClick={() => {
            setRetrying(true)
            onRetry()
          }}
        >
          {retrying ? 'Reconnecting…' : 'Retry'}
        </Button>
      </div>
    </main>
  )
}
