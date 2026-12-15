// Calls to the Go server, proxied by the rewrite in next.config.js. The
// session cookie is same-origin, so fetch sends it automatically. Every API
// module goes through request().
export const BASE_URL = '/api'

export class ApiError extends Error {
  status: number

  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

// A request that gets no answer in this long is sent again. Over a forwarded
// port, now and then a request hangs for a minute or more while the same
// request sent again answers in under a second.
const TIMEOUT_MS = 10_000
const ATTEMPTS = 3
// Answers that mean the forwarding failed, not the request
const GATEWAY_ERRORS = [502, 503, 504]

// Changes never sent again: logging in and signing up aren't behind the
// server's repeat check, and these can rightly take longer than the timeout
// (an AI review, an import, a report)
const NO_RETRY = ['/auth/', '/activity/', '/admin/reports']

// A random ID for one change. randomUUID is missing on plain-http pages
// (e.g. opened by the computer's IP address), where this stands in.
function newKey(): string {
  return typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID()
    : `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}-${Math.random().toString(36).slice(2)}`
}

// Sends a request, sending it again when it hangs, can't connect, or the
// forwarding fails. A change goes with an Idempotency-Key, the same on every
// try, so if a try that seemed lost did arrive, the server makes the change
// once and answers the others with that result.
async function fetchRetrying(url: string, init: RequestInit, isLoad: boolean): Promise<Response> {
  for (let attempt = 1; ; attempt++) {
    const controller = new AbortController()
    const timeout = setTimeout(() => controller.abort(), TIMEOUT_MS)
    try {
      const res = await fetch(url, { ...init, signal: controller.signal })
      if (!GATEWAY_ERRORS.includes(res.status) || attempt === ATTEMPTS) return res
    } catch (e) {
      if (attempt === ATTEMPTS) {
        if (controller.signal.aborted) {
          throw new ApiError(
            0,
            isLoad
              ? 'The server is taking too long to answer. Check your connection and try again.'
              : 'The server is taking too long to answer, so this may not have been saved. Reload the page to check before trying again.',
          )
        }
        throw e
      }
    } finally {
      clearTimeout(timeout)
    }
  }
}

export async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const isForm = init?.body instanceof FormData
  const isLoad = (init?.method ?? 'GET').toUpperCase() === 'GET'
  // An upload's body is large and may take a while, so it goes once
  const canRetry = isLoad || (!isForm && !NO_RETRY.some((prefix) => path.startsWith(prefix)))
  const options = {
    ...init,
    headers: {
      ...(isForm ? {} : { 'Content-Type': 'application/json' }),
      ...(canRetry && !isLoad ? { 'Idempotency-Key': newKey() } : {}),
      ...init?.headers,
    },
  }
  const url = `${BASE_URL}${path}`
  const res = canRetry ? await fetchRetrying(url, options, isLoad) : await fetch(url, options)
  if (res.status === 204) {
    return undefined as T
  }
  // The Go server sends {"error": "..."} on failure
  const body = await res.json().catch(() => null)
  if (!res.ok) {
    throw new ApiError(res.status, body?.error ?? `Request failed: ${res.status} ${res.statusText}`)
  }
  return body as T
}

// A request with a JSON body
export const json = (method: string, body: unknown): RequestInit => ({ method, body: JSON.stringify(body) })
