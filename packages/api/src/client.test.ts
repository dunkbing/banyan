import { expect, test } from 'bun:test'
import { createBanyanClient } from './client'
import { me, setupStatus } from './generated/sdk.gen'

function recordingFetch(response: () => Response) {
  const requests: Request[] = []
  const fetch = async (request: Request) => {
    requests.push(request)
    return response()
  }
  return { requests, fetch }
}

test('sends the bearer token and contract header on every request', async () => {
  let token = 'token-one'
  const { requests, fetch } = recordingFetch(() => Response.json({ complete: true }))
  const client = createBanyanClient({ baseUrl: 'https://banyan.example.test', fetch, token: () => token })

  await setupStatus({ client })
  token = 'token-two'
  await setupStatus({ client })

  expect(requests.map((request) => request.url)).toEqual([
    'https://banyan.example.test/api/v1/setup/status',
    'https://banyan.example.test/api/v1/setup/status',
  ])
  expect(requests.map((request) => request.headers.get('authorization'))).toEqual([
    'Bearer token-one',
    'Bearer token-two',
  ])
  expect(requests.map((request) => request.headers.get('x-banyan-contract'))).toEqual(['banyan-api-v1', 'banyan-api-v1'])
})

test('omits the Authorization header when there is no token', async () => {
  const { requests, fetch } = recordingFetch(() => Response.json({ complete: true }))
  const client = createBanyanClient({ baseUrl: 'https://banyan.example.test', fetch, token: () => null })

  await setupStatus({ client })

  expect(requests[0]?.headers.get('authorization')).toBeNull()
})

test('reports an expired session once and rejects with the problem', async () => {
  let unauthorized = 0
  const { fetch } = recordingFetch(() =>
    Response.json(
      {
        type: 'https://docs.banyan.invalid/problems/authentication-required',
        title: 'Authentication required',
        status: 401,
        code: 'authentication_required',
        detail: 'A valid session is required.',
        instance: '/api/v1/auth/me',
        request_id: 'request-one',
      },
      { status: 401, headers: { 'content-type': 'application/problem+json' } },
    ),
  )
  const client = createBanyanClient({
    baseUrl: 'https://banyan.example.test',
    fetch,
    token: () => 'stale-token',
    onUnauthorized: () => unauthorized++,
  })

  await expect(me({ client, throwOnError: true })).rejects.toMatchObject({
    status: 401,
    code: 'authentication_required',
    detail: 'A valid session is required.',
  })
  expect(unauthorized).toBe(1)
})

test('rejects an answer that a proxy redirected to another origin', async () => {
  const fetch = async () => {
    const page = new Response('<html>Sign in</html>', { headers: { 'content-type': 'text/html' } })
    Object.defineProperty(page, 'url', { value: 'https://team.cloudflareaccess.com/cdn-cgi/access/login/banyan.example.test' })
    return page
  }
  const client = createBanyanClient({ baseUrl: 'https://banyan.example.test', fetch, token: () => null })

  await expect(setupStatus({ client, throwOnError: true })).rejects.toMatchObject({ status: 502, code: 'proxy_redirect' })
})

test('accepts an answer from the same origin', async () => {
  const fetch = async () => {
    const answer = Response.json({ complete: true })
    Object.defineProperty(answer, 'url', { value: 'https://banyan.example.test/api/v1/setup/status' })
    return answer
  }
  const client = createBanyanClient({ baseUrl: 'https://banyan.example.test', fetch, token: () => null })

  expect((await setupStatus({ client, throwOnError: true })).data).toEqual({ complete: true })
})
