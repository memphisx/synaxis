import test from 'node:test'
import assert from 'node:assert/strict'
import { recentWorkspaces, projectPresets, withinRoot } from './workspaces.js'

test('recent workspaces are ordered, bounded and scoped to the current root', () => {
  const paths = [
    '/work/a',
    '/work/b',
    '/work/a',
    '/work/.private',
    '/work2',
    '/work/../other',
    '/work/',
    '/work//a',
    '/work',
  ]
  const Sessions = paths.map((WorkDir) => ({ WorkDir }))
  Sessions.push({ WorkDir: '/work/c', Status: 'failed' })
  assert.deepEqual(recentWorkspaces({ Sessions, LaunchRoot: '/work' }), [
    '/work',
    '/work/a',
    '/work/b',
  ])
  assert.equal(recentWorkspaces({ Sessions }).length, 8)
  assert.equal(withinRoot('/other', ''), true)
})

test('project presets respect the machine, archive state, tool and directory policy', () => {
  const node = {
    Name: 'desk',
    Tools: ['Codex'],
    CanSetWorkDir: true,
    LaunchRoot: '/work',
    Machine: { Archived: { Codex: ['old'] } },
  }
  const role = {
    Role: 'Review',
    Client: 'desk',
    Profile: 'default',
    Tool: 'Codex',
  }
  const p = {
    Name: 'Pilot',
    Team: [
      role,
      { ...role, Client: 'lab' },
      { ...role, Tool: 'Hermes' },
      { ...role, WorkDir: '/other' },
      { ...role, Profile: 'old' },
    ],
  }
  const options = projectPresets([p, { ...p, Archived: true }], node)
  assert.deepEqual(
    options.map((o) => o.disable),
    [false, true, true, true],
  )
  assert.equal(options[0].label, 'Pilot · Review · Codex / default')
})
