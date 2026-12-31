import test from 'node:test'
import assert from 'node:assert/strict'
import { githubProject, reviewLinks } from './pullRequest.js'
test('link to a published revision separately from the current branch', () => {
  const handoff = { Head: 'e'.repeat(40), Branch: 'synaxis/review' }
  const repo = 'git@github.com:team/app.git'
  const urls = reviewLinks(repo, 'main', handoff)
  assert.equal(
    urls.commit,
    'https://github.com/team/app/compare/main...' + handoff.Head,
  )
  assert.equal(
    urls.proposal,
    'https://github.com/team/app/compare/main...synaxis/review?expand=1',
  )
  assert.equal(reviewLinks(repo, 'synaxis/review', handoff).proposal, '')
  assert.equal(
    reviewLinks(repo, 'main', { ...handoff, Branch: '' }).proposal,
    '',
  )
  assert.equal(reviewLinks(repo, '../bad', handoff), null)
  assert.equal(
    githubProject('https://github.com/x/y/'),
    'https://github.com/x/y',
  )
  for (const input of [
    'https://github.com.example/a/b',
    'https://user@github.com/x/y',
    'https://github.com/x/..',
    'https://github.com/x/y?secret=1',
    'file:///tmp/checkout',
  ])
    assert.equal(githubProject(input), '')
})

test('cancel review when either revision changes and never send credentials', async (t) => {
  const { publicPulls } = await import('./pullRequest.js')
  let calls = 0
  t.mock.method(globalThis, 'fetch', async (url, opts) => {
    assert(url.startsWith('https://api.github.com/repos/team/app/pulls/1'))
    assert.equal(opts.credentials, 'omit')
    assert.equal(opts.referrerPolicy, 'no-referrer')
    assert.equal(opts.redirect, 'error')
    calls++
    return Response.json(
      url.endsWith('/1')
        ? { head: { sha: calls === 1 ? 'old' : 'new' }, base: { sha: 'base' } }
        : [],
    )
  })
  await assert.rejects(
    publicPulls('https://github.com/team/app', 1),
    /branch changed/,
  )
  await assert.rejects(
    publicPulls('https://example.invalid/team/app', 1),
    /GitHub repository/,
  )
  assert.equal(calls, 4)
})
