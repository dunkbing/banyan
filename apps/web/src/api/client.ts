import { createBanyanClient, type BanyanClientOptions } from '@banyan/api/client'

export { CONTRACT_ID } from '@banyan/api/generated/contract'

type ApiClientOptions = Pick<BanyanClientOptions, 'fetch' | 'onUnauthorized' | 'onPaymentRequired'>

export const UNAUTHORIZED_EVENT = 'banyan:unauthorized'
/** Banyan Cloud refused a write: the workspace is read-only or at a trial limit; `detail` is the server's message. */
export const PAYMENT_REQUIRED_EVENT = 'banyan:payment-required'

export function createApiClient(options: ApiClientOptions = {}) {
  return createBanyanClient({
    ...options,
    baseUrl: globalThis.location?.origin ?? 'http://localhost',
    credentials: 'include',
  })
}

export const apiClient = createApiClient({
  onUnauthorized: () => window.dispatchEvent(new Event(UNAUTHORIZED_EVENT)),
  onPaymentRequired: (detail) => window.dispatchEvent(new CustomEvent(PAYMENT_REQUIRED_EVENT, { detail })),
})
