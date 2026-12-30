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
