// Run from the repository root after building web/dist. All HTTP and WebSocket
// traffic is intercepted. Only assets from the local production build are served.
import { chromium } from 'playwright-core'
import { mkdir, writeFile } from 'node:fs/promises'
import { join, resolve, sep } from 'node:path'
const out = process.argv[2] || '.cache/visual'
const root = resolve(process.argv[3] || 'web/dist')
await mkdir(out, { recursive: true })
const browser = await chromium.launch({ executablePath: process.env.CHROME })
const now = Date.now()
const time = (seconds) => new Date(now - seconds * 1000).toISOString()
const names = ['Atlas', 'Orion', 'Lyra', 'Vega']
const providers = ['Codex', 'Claude Code', 'Hermes']
const titles = [
  'Fix retry logic',
  'Review API changes',
  'Run integration tests',
  'Update changelog',
  'Check release notes',
]
const ids = titles.map((_, i) => 'synaxis-fixture-000' + i)
const labels = Object.fromEntries(
  ids.map((id, i) => [id, { Title: titles[i] }]),
)
const text = [
  '› Check how the migration handles retries.',
  '',
  '• I found two paths that schedule a second request.',
  '  The first path retries the',
  '  entire operation even when',
  '  the server has already',
  '  accepted the change.',
  '',
  '  ▸ Explored files · read 3 files',
  '',
  '• I capped the retry delay at',
  '  30 seconds and added a test',
  '  for repeated requests.',
  '',
  '  ✓ Updated src/http/retry.ts',
  '  - const wait = delay * 2 ** attempt',
  '  + const wait = Math.min(30000, delay * 2 ** attempt)',
  '',
  '  ✓ 28 tests passed in 1.84s',
  '',
  '• Checking the change against',
  '  the API contract now.',
].join('\r\n')
function fixtures(mode, i) {
  if (mode === 'empty') return {}
  return Object.fromEntries(
    names.map((Name, j) => {
      const online = mode !== 'offline' && j !== 3
      const list = [[3, 0], [1, 4], [2], []][j]
      const Sessions = list.map((k) => ({
        ID: ids[k],
        Profile: ['work', 'release', 'ci', 'docs', 'work'][k],
        Tool: providers[k % 3],
        WorkDir: '~/Git/harbour',
        Status: 'running',
        CPU: Math.round(
          24 + 13 * Math.cos(i * 0.8 + k) + 9 * Math.sin(i * 2.5),
        ),
        RSS: 1024 * (620 + Math.round(125 * Math.cos(i * 0.4)) + k * 100),
        Output: Buffer.from(text).toString('base64'),
        Offset: 0,
        Columns: 72,
      }))
      return [
        Name,
        {
          Name,
          Online: online,
          Seen: time((30 - i) * 2),
          Sessions,
          Labels: labels,
          Tools: providers,
          TaskTools: providers,
          CanOpenProvider: true,
          CanJoinCodex: true,
          CanSetWorkDir: true,
          CanAdjust: true,
          CanCheckProfile: true,
          CanProfileLogin: true,
          CanTimeRuns: true,
          CanRunOnce: true,
          CanEditProfiles: true,
          LimitMode: 'watchdog',
          Capacity: { Limit: 12 },
          Host: {
            CPU: 32 - j * 6,
            Memory: 24 * 2 ** 30,
            Available: 11 * 2 ** 30,
            Disk: 440 * 2 ** 30,
            Free: 210 * 2 ** 30,
            Uptime: 32011,
            Versions: {
              Codex: '0.180.0',
              'Claude Code': '2.1.358',
              Hermes: '1.6.0',
            },
            Options: { Codex: { Efforts: ['low', 'medium', 'high'] } },
          },
          Machine: {
            OS: j ? 'linux' : 'darwin',
            Arch: j === 1 ? 'amd64' : 'arm64',
            CPUs: 12,
            Profiles: {
              Codex: ['work', 'docs', 'ext-personal'],
              'Claude Code': ['release'],
              Hermes: ['ci'],
            },
            Links: { Codex: { 'ext-personal': 'System default' } },
          },
          LoadedCodex: j
            ? null
            : {
                Threads: ['active', 'approval', 'idle'].map((State, k) => ({
                  ID: '01912345-aaaa-4444-bbbb-12345678901' + k,
                  Profile: 'ext-personal',
                  State,
                  Updated: Math.floor(now / 1000) - k * 135,
                })),
              },
        },
      ]
    }),
  )
}
const tasks = ['question', 'pending', 'review'].map((Status, i) => ({
  ID: 'task' + i,
  From: names[i],
  To: i ? names[i + 1] : '',
  Description: [
    'Review API changes',
    'Test the retry patch',
    'Publish test summary',
  ][i],
  Status,
  Updated: time(120 + i * 180),
  Created: time(500),
  Messages: [],
  Choices: i ? [] : ['Staging', 'Local'],
}))
const pages = [
  'Overview',
  'Sessions',
  'Clients',
  'Profiles',
  'New session',
  'Inbox',
  'Approvals',
  'Projects',
  'Delegations',
  'Factory',
  'Supervision',
  'Analytics',
  'History',
  'Settings',
]
let failed = false
const checks = []
async function capture(theme, width, height) {
  const context = await browser.newContext({
    viewport: { width, height },
    colorScheme: theme,
    serviceWorkers: 'block',
  })
  const p = await context.newPage()
  p.setDefaultTimeout(4000)
  let mode = 'busy',
    socket,
    errors = []
  p.on('pageerror', (e) => {
    console.log('ERROR', e.message)
    errors.push(e.message)
    failed = true
  })
  await p.route('**/*', async (route) => {
    const url = new URL(route.request().url())
    if (url.origin !== 'http://synaxis.test') return route.abort()
    const path = url.pathname
    if (path === '/' || path.startsWith('/assets/')) {
      const file = resolve(root, path === '/' ? 'index.html' : path.slice(1))
      if (file.startsWith(root + sep)) return route.fulfill({ path: file })
    }
    if (
      path === '/api' &&
      route.request().postDataJSON()?.Action === 'codex-captions'
    ) {
      return route.fulfill({
        json: Object.fromEntries(
          [
            'Investigate build cache',
            'Review compiler changes',
            'Refactor receipt totals',
          ].map((Title, k) => [
            'ext-personal/01912345-aaaa-4444-bbbb-12345678901' + k,
            { Title, Folder: k === 1 ? 'Beacon' : 'Harbour' },
          ]),
        ),
      })
    }
    const data = {
      '/auth/status': { setup: false },
      '/auth/login': { token: 'fixture', role: 'owner' },
      '/auth/pairings': [{ Name: 'Atlas', State: 'active', ID: 'test' }],
      '/history': {
        Atlas: ids.map((ID, i) => ({
          ID,
          Tool: providers[i % 3],
          Status: 'exited',
          Usage: {
            Input: 5400 + i * 180,
            Output: 860 + i * 40,
            USD: 0.18 + i * 0.03,
          },
          Profile: 'work',
          FirstSeen: time(2700 + i * 300),
          Ended: time(1200 + i * 300),
          Label: labels[ID],
          WorkDir: '/workspace/harbour',
        })),
      },
      '/tasks': {
        Tasks: tasks,
        Projects: [
          {
            Archived: false,
            Name: 'Harbour',
            ID: 'harbour',
            Goal: 'Prepare the release candidate',
            Roles: [],
            Notes: [],
          },
        ],
        Clients: names,
        Revision: 'demo',
      },
    }
    return route.fulfill({ json: data[path] || [] })
  })
  await p.routeWebSocket('**/events', (ws) => {
    socket = ws
    ws.onMessage(() => {
      for (let i = 0; i <= 30; i++) ws.send(JSON.stringify(fixtures(mode, i)))
    })
  })
  const pulse = () => socket?.send(JSON.stringify(fixtures(mode, 30)))
  const timer = setInterval(pulse, 2400)
  const tag = theme + '-' + width + '-'
  async function shot(label) {
    await p.waitForTimeout(140)
    await p.evaluate(async () => {
      await document.fonts.ready
      window.scrollTo(0, 0)
    })
    const report = await p.evaluate(() => {
      const box = (s) => document.querySelector(s)?.getBoundingClientRect()
      const visible = (s) =>
        [...document.querySelectorAll(s)].filter(
          (x) => x.getBoundingClientRect().width,
        )
      return {
        missingSquircle: visible(
          '.sessionrow, .clients .tool, .local-profiles button, .feed .author, .send-message',
        ).some((el) => !el.querySelector('.hd-squircle')),
        avatars: visible('.hd-avatar').length,
        overflow: document.documentElement.scrollWidth - innerWidth,
        chart: Math.max(
          0,
          ...visible('.details .metric svg').map((el) => el.clientHeight),
        ),
        pane: Math.round(box('.session-work')?.width || 0),
        inspector: Math.round(box('.details')?.width || 0),
        clipped: visible('[aria-label="Session view"] button').some(
          (el) =>
            el.scrollHeight > el.clientHeight + 1 ||
            el.scrollWidth > el.clientWidth + 1 ||
            el.clientHeight < 32,
        ),
        composerCovered: visible('.session-work .composer').some((el) => {
          const rect = el.getBoundingClientRect()
          return (
            rect.bottom > innerHeight ||
            !el.contains(
              document.elementFromPoint(
                rect.left + rect.width / 2,
                rect.bottom - 8,
              ),
            )
          )
        }),
        height: document.documentElement.scrollHeight,
      }
    })
    const name = tag + label
    checks.push({ name, ...report, errors: errors.splice(0) })
    if (
      report.overflow > 1 ||
      report.chart > 64 ||
      report.clipped ||
      report.missingSquircle ||
      (['Overview', 'Clients', 'Profiles', 'Chat'].includes(label) &&
        !report.avatars) ||
      (label === 'Chat' && width === 390 && report.composerCovered) ||
      (width >= 1280 &&
        ['Sessions', 'Chat'].includes(label) &&
        report.pane <= report.inspector)
    ) {
      failed = true
      console.log('layout', name, report)
    }
    await p.screenshot({
      path: join(out, name + '.png'),
      animations: 'disabled',
      fullPage: true,
    })
  }
  try {
    await p.goto('http://synaxis.test/')
    await p.getByLabel('Username', { exact: true }).waitFor()
    await shot('Login')
    await p.getByLabel('Username', { exact: true }).fill('operator')
    await p.getByLabel('Password', { exact: true }).fill('mock-password-only')
    await p.getByRole('button', { name: 'Sign in', exact: true }).click()
    await p.locator('.fleet').waitFor()
    for (const name of pages) {
      await p.evaluate(
        (n) => (location.hash = n.toLowerCase().replace(' ', '-')),
        name,
      )
      if (name === 'Sessions') await p.locator('.xterm').first().waitFor()
      await shot(name)
      if (name === 'Sessions') {
        const click = (name) =>
          p.getByRole('button', { name, exact: true }).click()
        await click('Chat')
        await shot('Chat')
        await click('Split view')
        await p.getByLabel('Monitor session').click()
        await p.getByRole('option').first().click()
        await shot('Chat split')
        await click('Terminal')
        await shot('Terminal split')
        await click('Close split')
        await p.locator('.codex-live summary').first().click()
        await shot('Discovered')
        await p.locator('.open-conversation').click()
        await p.locator('.focused .xterm').waitFor()
        await shot('Conversation terminal')
        await click('Chat')
        await p.locator('.focused .feed').waitFor()
        await shot('Conversation chat')
        await p.getByRole('link', { name: '← Sessions' }).click()
      }
    }
    await p.evaluate(() => (location.hash = 'overview'))
    for (mode of ['offline', 'empty']) {
      pulse()
      await shot(mode)
    }
  } finally {
    clearInterval(timer)
    await context.close()
  }
}
try {
  for (const variant of [
    ['dark', 1554, 1018],
    ['light', 1440, 1000],
    ['dark', 390, 844],
    ['light', 390, 844],
  ]) {
    await capture(...variant)
    console.log('Audited', ...variant)
  }
} finally {
  await writeFile(join(out, 'results.json'), JSON.stringify(checks, null, 2))
  await browser.close()
}
if (failed) process.exitCode = 1
