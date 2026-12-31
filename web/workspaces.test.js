import test from 'node:test'
import assert from 'node:assert/strict'
import {
  recentWorkspaces,
  projectPresets,
  projectSessions,
  projectRoleIssue,
  withinRoot,
} from './workspaces.js'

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

test('matching folders require the same client and explicit path, even with repeated roles', () => {
  const role = { Client: 'desk', WorkDir: '/app' }
  const project = {
    Folder: { Client: 'lab', Path: '/app' },
    Team: [role, role, { Client: 'other' }],
  }
  const Sessions = ['/app', '/app2', '/app/sub', '', '/app'].map(
    (WorkDir, i) => ({
      WorkDir,
      ID: String(i),
      Status: i === 4 ? 'exited' : 'running',
    }),
  )
  const node = { Online: true, Sessions }
  const nodes = { desk: node, lab: { ...node, Online: false }, other: node }
  const matches = projectSessions(project, nodes)
  assert.deepEqual(
    matches.map((m) => [m.client, m.session.ID]),
    [['desk', '0']],
  )
  assert.equal(
    projectSessions({ ...project, Team: [] }, { lab: node }).length,
    1,
  )
  assert.deepEqual(projectSessions(undefined, nodes), [])
})

test('project roles explain blocked launches', () => {
  const role = { Tool: 'Codex', Profile: 'work', WorkDir: '/work/app' }
  const node = { Tools: ['Codex'], CanSetWorkDir: true, LaunchRoot: '/work' }
  assert.equal(projectRoleIssue(role, node), '')
  assert.equal(projectRoleIssue(role, undefined), 'Client offline')
  assert.equal(
    projectRoleIssue(role, { ...node, CanSetWorkDir: false }),
    'Custom folders disabled',
  )
  assert.equal(
    projectRoleIssue(role, {
      ...node,
      Machine: { Archived: { Codex: ['work'] } },
    }),
    'Profile archived',
  )
  assert.equal(
    projectRoleIssue(role, { ...node, LaunchRoot: '/other' }),
    'Folder outside launch root',
  )
})
