import { ref } from 'vue'

// API endpoints never navigate. Stop redirects before the browser can forward
// a POST body or turn a sign-in page into a successful command response.
export const accessIssue = ref('')
export function accessFailure(response, path) {
  const html = /^text\/html\b/i.test(response.headers.get('content-type') || '')
  if (
    response.type === 'opaqueredirect' ||
    response.redirected ||
    (html && (response.ok || [401, 403].includes(response.status))) ||
    (path === '/auth/status' && [401, 403].includes(response.status))
  )
    return 'gateway'
  if (
    response.status === 401 &&
    ![
      '/auth/login',
      '/auth/phone-connect',
      '/auth/setup',
      '/auth/logout',
    ].includes(path)
  )
    return 'account'
  return ''
}

export async function apiFetch(path, options = {}) {
  if (accessIssue.value && path !== '/auth/logout' && path !== '/auth/status')
    throw Error('Sign-in required.')
  const response = await fetch(path, { ...options, redirect: 'manual' })
  const issue = accessFailure(response, path)
  if (issue) {
    if (!accessIssue.value) accessIssue.value = issue
    throw Error('Sign-in required.')
  }
  // A normal permission denial must not interrupt other operators' work.
  if (response.status === 403 && path !== '/auth/status') void checkAccess()
  return response
}

let pending
export function checkAccess() {
  if (pending) return pending
  pending = probe().finally(() => {
    pending = undefined
  })
  return pending
}

async function probe() {
  try {
    const response = await fetch('/auth/status', {
      cache: 'no-store',
      redirect: 'manual',
      signal: AbortSignal.timeout(6000),
    })
    if (accessFailure(response, '/auth/status')) {
      if (!accessIssue.value) accessIssue.value = 'gateway'
      return false
    }
    if (!response.ok) return false
    const status = await response.json()
    return typeof status?.setup === 'boolean'
  } catch {
    // Offline, timeout and temporary deployment failures aren't sign-in challenges.
    return false
  }
}
