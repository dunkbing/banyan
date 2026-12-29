import { BanyanUnavailable } from '@/components/common/BanyanUnavailable'
import { retryConnection, useConnection } from '@/lib/connection'

/**
 * "Banyan is unavailable" over the whole app when the connection is still down after a minute. The app stays mounted
 * below, so nothing is lost when the connection is back and the screen goes away. Banyan keeps trying by itself.
 */
export function ConnectionScreen() {
  const { phase } = useConnection()
  if (phase !== 'failed') return null
  return <BanyanUnavailable overlay detail="Banyan could not reconnect. It keeps trying, and you can retry now." onRetry={retryConnection} />
}
