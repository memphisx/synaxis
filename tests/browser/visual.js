// Run from the repository root after building web/dist. All HTTP and WebSocket
// traffic is intercepted. Only assets from the local production build are served.
import { checkIcons } from './icons.js'
import { createRequire } from 'node:module'
import { chromium } from 'playwright-core'
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { join, resolve, sep } from 'node:path'
const out = process.argv[2] || '.cache/visual'
const root = resolve(process.argv[3] || 'web/dist')
await mkdir(out, { recursive: true })
const browser = await chromium.launch({ executablePath: process.env.CHROME })
const axePath =
  process.env.SYNAXIS_TEST_ACCESSIBILITY === '1'
    ? createRequire(import.meta.url).resolve('axe-core/axe.min.js')
    : null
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
  'Audit retry policy',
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
const structured =
  [
    {
      type: 'item.completed',
      item: {
        type: 'command_execution',
        status: 'completed',
        command: 'go test ./...',
        aggregated_output: 'ok  retry  1.84s',
      },
    },
    {
      type: 'item.completed',
      item: {
        type: 'agent_message',
        text: '**28 tests passed.** The retry delay is now capped at 30 seconds.\n\n`retry.ts` still retries all status codes. I recommend excluding non-retryable client errors.',
      },
    },
    {
      type: 'turn.completed',
      usage: { input_tokens: 2304, output_tokens: 352 },
    },
  ]
    .map((e) => JSON.stringify(e))
    .join('\r\n') + '\r\n'
const picker =
  '\r\n'.repeat(24) +
  '──── 0 / 0 · 100% ─\r\n enter resume  esc start new  ^c quit  tab focus sort/filter\r\n^o comfortable view  ^t transcript  ^e expand  ↑/↓ browse'
function fixtures(mode, i) {
  if (mode === 'empty') return {}
  return Object.fromEntries(
    names.map((Name, j) => {
      const online = mode !== 'offline' && j !== 3
      const list = [[3, 5, 0], [1, 4], [2], []][j]
      const Sessions = list.map((k) => ({
        ID: ids[k],
        ...(k === 1
          ? { ProviderIssue: 'auth', ProviderIssueAt: time(36000) }
          : {}),
        Profile: ['work', 'release', 'ci', 'docs', 'work', 'work'][k],
        Tool: k === 5 ? 'Codex' : providers[k % 3],
        WorkDir: k === 0 ? '/workspace/harbour' : '~/Git/harbour',
        Status: k === 5 ? 'exited' : 'running',
        ...(k === 5 ? { OneShot: { Native: true }, CanContinue: true } : {}),
        CPU: Math.round(
          24 + 13 * Math.cos(i * 0.8 + k) + 9 * Math.sin(i * 2.5),
        ),
        RSS: 1024 * (620 + Math.round(125 * Math.cos(i * 0.4)) + k * 100),
        Output: Buffer.from(
          k === 5 ? structured : k === 3 ? picker : text,
        ).toString('base64'),
        Offset: 0,
        Columns: 72,
      }))
      return [
        Name,
        {
          Name,
          Online: online,
          ClientBuild: j === 2 ? 'development' : 'a'.repeat(40),
          Update: {
            Policy: j === 2 ? 'manual' : 'managed',
            Development: j === 2,
            Available: j < 2 ? 'v1.2.3' : '',
            Target: j < 2 ? 'b'.repeat(40) : '',
          },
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
          LocalTerminal: true,
          CanChooseLocalProfile: true,
          LimitMode: 'watchdog',
          Capacity: { Limit: 12 },
          Host: {
            GPUs:
              j === 1
                ? [
                    { Card: 0, Busy: 16 },
                    {
                      NVIDIA: true,
                      Card: 0,
                      Busy: 74,
                      Used: 6144 * 2 ** 20,
                      Total: 12288 * 2 ** 20,
                    },
                  ]
                : [],
            Sampled: time(30 - i),
            Recent: Array.from({ length: 60 }, (_, k) => ({
              Stamp: time(30 - i + (59 - k) * 10),
              CPU: k === 48 ? 97 : 32 + 12 * Math.sin(k + j),
              RAM: 50 + 10 * Math.cos(k / 4),
              GPU: j === 1 ? (k === 48 ? 99 : 74) : undefined,
            })),
            Trend: Array.from({ length: 45 }, (_, k) => ({
              Stamp: time((45 - k) * 60),
              CPU: 32 - j * 6 + 12 * Math.sin(k + j) + (k % 7) * 3,
              RAM: 50 + 15 * Math.sin(k / 6 + j) + (k % 5),
            })),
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
            Options: {
              Codex: { AppServer: true, Efforts: ['low', 'medium', 'high'] },
            },
          },
          Machine: {
            OS: j ? 'linux' : 'darwin',
            Arch: j === 1 ? 'amd64' : 'arm64',
            CPUs: 12,
            LocalProfiles: { Codex: 'work' },
            Archived: { Codex: ['retired'] },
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
const tasks = [
  'question',
  'pending',
  'review',
  'dispatched',
  'ready',
  'claimed',
  'completed',
  'completed',
].map((Status, i) => ({
  ID: 'task' + i,
  From: names[i % 4],
  To: i ? names[(i + 1) % 4] : '',
  SessionID: i === 3 ? ids[0] : undefined,
  Result: i === 6 ? '28 tests passed.' : undefined,
  Description: [
    'Where should I run the migration tests?',
    'Test the retry patch',
    'Publish test summary',
    'Verify the API retry budget',
    'Check the release notes for missing migration steps',
    'Compare memory usage on the integration branch',
    'Run the test suite',
    'Update the changelog',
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
async function capture(theme, width, height, mode = 'busy') {
  const context = await browser.newContext({
    viewport: { width, height },
    colorScheme: theme,
    hasTouch: width === 390,
    serviceWorkers: 'block',
  })
  const p = await context.newPage()
  p.setDefaultTimeout(4000)
  let challenge = false
  let socket,
    errors = []
  p.on('pageerror', (e) => {
    console.log('ERROR', e.message)
    errors.push(e.message)
    failed = true
  })
  await p.route('**/*', async (route) => {
    const url = new URL(route.request().url())
    if (
      url.origin === 'https://api.github.com' &&
      url.pathname.startsWith('/repos/demo/harbour/pulls')
    ) {
      if (
        route.request().headers().authorization ||
        route.request().headers().cookie ||
        route.request().headers().referer
      )
        throw Error('External lookup sent credentials or referrer')
      const pr = {
        number: 71,
        title: 'Update release checklist',
        state: 'open',
        head: { sha: 'a'.repeat(40), ref: 'release' },
        base: { sha: 'b'.repeat(40), ref: 'main' },
        changed_files: 1,
      }
      const json = url.pathname.endsWith('/pulls')
        ? [pr]
        : url.pathname.endsWith('/files')
          ? [
              {
                filename: 'release.md',
                additions: 1,
                deletions: 0,
                patch: '+Check rollback',
              },
            ]
          : url.pathname.endsWith('/reviews')
            ? [
                {
                  id: 10,
                  user: { login: 'reviewer' },
                  state: 'COMMENTED',
                  body: 'Ready to verify',
                  commit_id: 'c'.repeat(40),
                },
              ]
            : pr
      return route.fulfill({
        headers: { 'Access-Control-Allow-Origin': '*' },
        json,
      })
    }
    if (url.origin !== 'http://synaxis.test') return route.abort()
    const path = url.pathname
    if (challenge && path === '/auth/status')
      return route.fulfill({
        status: 302,
        headers: { location: 'https://login.example.invalid/' },
      })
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
    if (path === '/history' && url.searchParams.has('metrics')) {
      const name = url.searchParams.get('metrics')
      return route.fulfill({
        json:
          name === '*'
            ? mode === 'busy'
              ? { Retired: time(4000) }
              : {}
            : Array.from({ length: 1440 }, (_, i) => ({
                Stamp: time((1440 - i) * 60),
                CPU: i === 20 ? 99 : 23 + 17 * Math.sin(i / 36),
                RAM: 44 + 9 * Math.sin(i / 24),
                GPU: 60 + 21 * Math.sin(i / 60),
              })),
      })
    }
    const data = {
      '/auth/push': { count: 0, enabled: false, key: 'fixture' },
      '/auth/status': { setup: false, oidc: mode === 'busy' },
      '/auth/oidc/finish': { token: 'mock', role: 'owner' },
      '/auth/diagnostics': {
        Storage: 'PostgreSQL',
        Platform: 'linux/arm64',
        Revision: 'development',
        Runtime: 'go1.27.4',
        UptimeSeconds: 6500,
      },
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
        BudgetChannel: true,
        Tasks: tasks,
        Projects: [
          {
            Archived: false,
            Name: 'Harbour',
            BudgetUSD: 10,
            NotifyBudget: true,
            Instructions: '',
            Repository: 'https://github.com/demo/harbour',
            ID: 'harbour',
            Goal: 'Prepare the release candidate',
            Team: ['Codex', 'Claude Code'].map((Tool) => ({
              Tool,
              Role: Tool,
              Client: 'Atlas',
              WorkDir: '/workspace/harbour',
              Profile: 'default',
            })),
            Folder: {
              Client: 'Atlas',
              Path: '/workspace/harbour',
              Tools: ['Claude Code', 'Codex', 'Hermes'],
              Metadata: {
                Branch: 'feature/retries',
                Commit: 'd9cec17',
                Subject: 'Cap retry delays for API requests',
                Summary:
                  'A TypeScript client for the Harbour API with retries and request tracing.',
              },
            },
            Notes: [],
          },
          ...[
            'Beacon',
            'Relay',
            'Tide Charts',
            'Lighthouse',
            'Harbour docs',
          ].map((Name, i) => ({
            ID: 'other' + i,
            Name,
            Goal: '',
            Archived: false,
            Folder: {
              Client: names[i % 4],
              Path: '/workspace/' + Name,
              Metadata: {
                Branch: i === 2 ? 'feature/export' : 'main',
                Summary: 'Project workspace for ' + Name,
              },
            },
            Team: [
              {
                Client: names[i % 4],
                Tool: providers[i % 3],
                Role: providers[i % 3],
                WorkDir: '/workspace/' + Name,
                Profile: i === 0 ? 'retired' : 'default',
              },
            ],
          })),
        ],
        Clients: names,
        Revision: 'demo',
      },
    }
    if (mode === 'empty' || mode === 'paired') {
      data['/auth/pairings'] = []
      data['/history'] = {}
      data['/tasks'] = {
        Tasks: [],
        Projects: [],
        Clients: mode === 'paired' ? names : [],
        Revision: 'empty',
      }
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
    report.avatars = await p.evaluate(checkIcons)
    const name = tag + label
    if (axePath) {
      if (!(await p.evaluate(() => !!window.axe)))
        await p.addScriptTag({ path: axePath })
      report.accessibility = await p.evaluate(async () => {
        const { violations } = await window.axe.run(document, {
          runOnly: {
            type: 'tag',
            values: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'],
          },
        })
        return violations.map(({ id, nodes }) => ({
          id,
          nodes: nodes.map(({ target, failureSummary }) => ({
            target,
            failureSummary,
          })),
        }))
      })
      if (report.accessibility.length) {
        failed = true
        console.log(
          'accessibility',
          name,
          report.accessibility.map((v) => v.id),
        )
      }
    }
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
      // Measurements above use the real viewport. For the full document
      // capture, anchor the navigation to the end of the image so it
      // doesn't cover the content below the first screen.
      style:
        report.height > height
          ? `nav[aria-label="Workspace"]{bottom:${height - report.height}px!important}`
          : undefined,
      path: join(out, name + '.png'),
      animations: 'disabled',
      fullPage: true,
    })
  }
  try {
    await p.goto('http://synaxis.test/')
    await p.getByLabel('Username', { exact: true }).waitFor()
    if (mode === 'busy') {
      const link = p.getByRole('link', { name: 'Continue with single sign-on' })
      await link.waitFor()
      if ((await link.getAttribute('href')) !== '/auth/oidc/start')
        throw Error('Invalid SSO start')
      await shot('Login')
    }
    await p.getByLabel('Username', { exact: true }).fill('operator')
    await p.getByLabel('Password', { exact: true }).fill('mock-password-only')
    await p.getByRole('button', { name: 'Sign in', exact: true }).click()
    await p.locator('.fleet').waitFor()
    if (mode === 'paired') {
      await p.evaluate(() => (location.hash = 'delegations'))
      const create = p.getByRole('button', { name: 'New task', exact: true })
      await create.waitFor()
      if (await p.locator('main .q-field:visible').count())
        throw Error('Filters before first assignment')
      await shot('First task')
      await create.click()
      await p.getByLabel('Task description').waitFor()
      return
    }
    if (mode === 'busy') {
      for (const name of pages) {
        await p.evaluate(
          (n) => (location.hash = n.toLowerCase().replace(' ', '-')),
          name,
        )
        if (name === 'Sessions') await p.locator('.xterm').first().waitFor()
        await shot(name)
        if (name === 'Projects') {
          await p.locator('.project-row').nth(1).click()
          await p.getByText('Profile archived', { exact: true }).waitFor()
          if (
            !(await p
              .getByRole('button', { name: 'Prepare session', exact: true })
              .isDisabled())
          )
            throw Error('Archived role enabled')
          const back = p.getByText('Back to projects', { exact: true })
          if (await back.isVisible()) await back.click()
          await p.locator('.project-row').first().click()
          await shot('Project detail')
          const pulls = p.locator('.public-pulls')
          await pulls.getByText('Pull requests', { exact: true }).click()
          await pulls
            .getByRole('button', { name: 'Load open pull requests' })
            .click()
          await pulls.getByRole('button', { name: /#71/ }).click()
          await pulls.getByText(/earlier revision/).waitFor()
          await pulls.getByText(/release.md/).click()
          await pulls.getByText('+Check rollback', { exact: true }).waitFor()
          await shot('Pull request review')
          await pulls.getByText('Pull requests', { exact: true }).click()
          await p
            .getByRole('button', { name: 'Draft description', exact: true })
            .click()
          await shot('Project draft')
          await p
            .getByRole('button', { name: 'Close draft', exact: true })
            .click()
          await p
            .getByRole('button', { name: 'Edit project', exact: true })
            .click()
          const watch = p.getByRole('switch', {
            name: 'Send alerts at 80% and 100% of target',
          })
          if ((await watch.getAttribute('aria-checked')) !== 'true')
            throw Error('Missing project watch')
          await shot('Project edit')
          await p.getByRole('button', { name: 'Cancel', exact: true }).click()
          await p
            .getByRole('button', { name: 'New project', exact: true })
            .click()
          const manual = p.getByLabel('Project name')
          await manual.fill('Keep this draft')
          await p
            .getByRole('button', {
              name: 'Import existing projects from a machine',
            })
            .click()
          if (
            (await manual.isVisible()) ||
            (await p.getByRole('button', { name: 'Save project' }).isVisible())
          )
            throw Error('Manual editor visible while importing')
          await shot('Project import')
          await p.getByRole('button', { name: 'Create manually' }).click()
          if ((await manual.inputValue()) !== 'Keep this draft')
            throw Error('Project draft lost')
          await p.getByRole('button', { name: 'Cancel', exact: true }).click()
          await p.locator('.project-session').click()
          await p.waitForURL('**/#sessions/Atlas/' + ids[0])
          await p.locator('.conversation-bar').waitFor()
        }
        if (name === 'Profiles') {
          await p
            .locator('.local-profiles button')
            .filter({ hasText: 'CLI default' })
            .first()
            .click()
          await p.getByRole('button', { name: 'Clear CLI default' }).waitFor()
          await shot('Local default')
        }
        if (name === 'Clients') {
          const summary = p.locator('.updates > summary')
          await summary.click()
          await p
            .getByRole('button', { name: 'Update eligible clients' })
            .click()
          await p.getByRole('button', { name: 'Start update' }).waitFor()
          await shot('Client updates')
          await p
            .locator('.updates')
            .getByRole('button', { name: 'Cancel' })
            .click()
          await summary.click()
          const measured = await p
            .locator('.machine-list button:has(.mini-trends)')
            .evaluateAll((rows) =>
              rows.map((row) => {
                const graph = row.querySelector('.mini-trends')
                const height = row.offsetHeight
                graph.style.display = 'none'
                const before = row.offsetHeight
                graph.style.display = ''
                return [
                  before,
                  height,
                  graph.querySelectorAll('svg path').length,
                ]
              }),
            )
          console.log('Machine rows', width, JSON.stringify(measured))
          if (
            measured.length !== 3 ||
            measured.some(([a, b, n]) => a !== b || n !== 2)
          )
            throw Error('Machine trend layout')
          await p
            .locator('.machine-list button')
            .filter({ hasText: 'Orion' })
            .click()
          const gpu = p.locator('.gpu-row')
          await gpu.filter({ hasText: 'NVIDIA GPU 0' }).waitFor()
          if (
            (await gpu.count()) !== 2 ||
            !(
              await gpu.filter({ hasText: 'NVIDIA GPU 0' }).innerText()
            ).includes('6.0 / 12.0 GiB VRAM')
          )
            throw Error('Mixed GPU metrics')
          const meter = gpu.getByRole('progressbar', {
            name: 'NVIDIA GPU 0 utilization',
          })
          if ((await meter.getAttribute('value')) !== '74')
            throw Error('GPU utilization')
          await shot('GPU resources')
          await p.getByText('Recent host usage · 60 samples').click()
          await p.getByText('Peak 99.0%').waitFor()
          await shot('Background metrics')
          await p.getByLabel('Show hourly history from client').check()
          await p.getByText('Recent host usage · 45 samples').waitFor()
          await p
            .locator('.machine-list button')
            .filter({ hasText: 'Vega' })
            .click()
          await p.getByText(/Last sample ·/).waitFor()
          await p.getByText('Recent host usage · 60 samples').click()
          await p.getByText('Peak 97.0%').waitFor()
          await shot('Offline metrics')
          await p
            .locator('.machine-list button')
            .filter({ hasText: 'Retired' })
            .click()
          await p.locator('.day .CPU').waitFor()
          await p.locator('.day .CPU').click()
          await p.locator('.day table:visible').waitFor()
          await shot('Daily peaks')
          await p
            .locator('.machine-list button')
            .filter({ hasText: 'Atlas' })
            .click()
        }
        if (name === 'Settings') {
          await p.getByRole('button', { name: 'Check health' }).click()
          await p.getByText(/PostgreSQL · Read succeeded/).waitFor()
          const [download] = await Promise.all([
            p.waitForEvent('download'),
            p
              .getByRole('button', { name: 'Download report', exact: true })
              .click(),
          ])
          const raw = await readFile(await download.path(), 'utf8')
          const report = JSON.parse(raw)
          if (
            report.Storage !== 'PostgreSQL' ||
            report.Clients !== names.length ||
            Object.keys(report).length !== 11 ||
            [...names, ...ids, 'fixture', '/workspace/'].some((value) =>
              raw.includes(value),
            )
          )
            throw Error('Unexpected diagnostic export')
          await shot('System health')
        }
        if (name === 'New session') {
          if (await p.locator('.launch .q-select:visible').count())
            throw Error('Unexpected dropdown on launch')
          const mode = p.getByRole('button', {
            name: 'Structured chat',
            exact: true,
          })
          if ((await mode.getAttribute('aria-pressed')) !== 'true')
            throw Error('Codex should start in Chat')
          await p
            .getByLabel('Prompt', { exact: true })
            .fill('Review the API retry changes and run the integration tests.')
          await shot('Start chat')
          const png = await p.screenshot({
            clip: { x: 0, y: 0, width: 80, height: 80 },
          })
          await p.getByLabel('Choose an image').setInputFiles({
            name: 'sample.png',
            mimeType: 'image/png',
            buffer: png,
          })
          await p.getByAltText('Prepared image attachment').waitFor()
          await p.getByRole('button', { name: 'Remove image' }).click()
          if (await p.getByAltText('Prepared image attachment').count())
            throw Error('Image not removed')
          const draft = p.getByLabel('Prompt', { exact: true })
          const initial = await draft.inputValue()
          for (const target of ['Claude Code', 'Orion']) {
            await p
              .locator('.launch .pick[role=group] button')
              .filter({ hasText: target })
              .click()
            if (
              !(await draft.isVisible()) ||
              (await draft.inputValue()) !== initial
            )
              throw Error('Lost prompt on ' + target)
          }
        }
        if (['Inbox', 'Approvals'].includes(name)) {
          await p.locator('.task-row').first().click()
          await p
            .locator('.destinations')
            .getByRole('button', { name: 'Local' })
            .click()
          await shot(name + ' detail')
          if (name === 'Inbox') {
            const back = p.getByRole('button', { name: 'Back to inbox' })
            if (await back.isVisible()) await back.click()
            const issue = p.locator('.task-row').filter({ hasText: 'Sign-in' })
            await issue.waitFor()
            await issue.click()
            await p
              .getByRole('button', { name: 'Check profile', exact: true })
              .click()
            await p.locator('.profiles-page').waitFor()
            if (
              (await p
                .getByLabel('Profile name', { exact: true })
                .inputValue()) !== 'release'
            )
              throw Error('Wrong sign-in profile')
          }
        }
        if (name === 'Delegations') {
          const back = async () => {
            const b = p.getByRole('button', { name: 'Back to tasks' })
            if (await b.isVisible()) await b.click()
          }
          await p.locator('.task-row').first().click()
          await shot('Task detail')
          await back()
          await p
            .locator('.task-row')
            .filter({ hasText: 'Verify the API' })
            .click()
          await p.locator('.task-detail .run-vitals').waitFor()
          await shot('Running task')
          await back()
          await p.getByRole('button', { name: 'New task', exact: true }).click()
          await shot('New task')
          await p
            .locator('.compose')
            .getByRole('button', { name: 'Close', exact: true })
            .click()
          await p.getByLabel('Search tasks').fill('no-match-123')
          await p.getByText('No tasks match these filters.').waitFor()
          await p.getByLabel('Search tasks').fill('')
        }
        if (name === 'Sessions') {
          const click = (name) =>
            p.getByRole('button', { name, exact: true }).click()
          await click('Chat')
          await shot('Chat')
          const tabs = p.locator('.session-tabs button')
          const url = p.url()
          const draft = p.locator('.composer textarea')
          await draft.fill('Keep my draft')
          await tabs.first().click()
          await p.locator('.picker-notice').waitFor()
          if (
            p.url() !== url ||
            (await p.locator('.focused, .composer, .feed').count())
          )
            throw Error('Tab navigation or picker leaked into chat')
          await shot('Codex picker')
          await click('Switch to Terminal')
          await p
            .locator('.xterm-rows')
            .getByText(/enter resume/)
            .first()
            .waitFor()
          await tabs.nth(1).click()
          await p
            .locator('.feed strong')
            .filter({ hasText: '28 tests passed.' })
            .waitFor()
          await p.locator('.open-conversation').click()
          await p.locator('.focused .composer').waitFor()
          await shot('Structured conversation')
          if (width === 390) {
            await draft.fill('First line')
            await draft.press('Enter')
            if ((await draft.inputValue()) !== 'First line\n')
              throw Error('Touch Enter sent the draft')
            await p.setViewportSize({ width, height: 480 })
            await shot('Chat keyboard')
            const box = await draft.boundingBox()
            if (!box || box.y + box.height > 480)
              throw Error('Keyboard covered composer')
            await p.setViewportSize({ width, height })
            await draft.fill('')
          }
          await p.getByRole('link', { name: '← Sessions' }).click()
          await tabs.last().click()
          await click('Chat')
          await draft.waitFor()
          if ((await draft.inputValue()) !== 'Keep my draft')
            throw Error('Draft lost')
          challenge = true
          const oldSocket = socket
          await socket.close({ code: 1001 })
          await p.getByText('Sign-in required', { exact: true }).waitFor()
          await shot('Access expired')
          await click('Check access')
          await p.getByText(/Access is still unavailable/).waitFor()
          challenge = false
          await click('Check access')
          await p.locator('.access-notice').waitFor({ state: 'hidden' })
          if (
            socket === oldSocket ||
            (await draft.inputValue()) !== 'Keep my draft'
          )
            throw Error('Failed to reconnect with retained draft')
          await draft.fill('')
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
          await tabs.first().click()
          await click('Supervise')
          await p.locator('.review-target summary').click()
          await p
            .getByRole('group', { name: 'Backup client' })
            .getByRole('button', { name: 'Lyra' })
            .click()
          await p.getByRole('button', { name: '15 min', exact: true }).click()
          await p.getByText(/still queued after 15 min/).waitFor()
          await shot('Backup supervisor')
          await click('Close setup')
        }
      }
      await p.evaluate(() => (location.hash = 'overview'))
      mode = 'offline'
      pulse()
      await shot(mode)
      await socket.close({ code: 4001 })
      await p.getByText('Synaxis session expired', { exact: true }).waitFor()
      return
    }
    await shot(mode)
    for (const page of pages.slice(1, -1)) {
      await p.evaluate(
        (name) => (location.hash = name.toLowerCase().replace(' ', '-')),
        page,
      )
      await p.waitForFunction(
        (n) => location.hash === '#' + n.toLowerCase().replace(' ', '-'),
        page,
      )
      await p.waitForTimeout(80)
      const blank = p.locator('main .empty-state:visible')
      await blank.first().waitFor()
      if (
        (await blank.count()) !== 1 ||
        (await p.locator('main .q-field:visible').count()) ||
        (await p.locator('main button:visible').count()) >
          (['Inbox', 'Approvals'].includes(page) ? 0 : 1)
      )
        throw Error('Unexpected controls on empty ' + page)
      await shot('Empty ' + page)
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
    ['dark', 1024, 768],
    ['light', 820, 1180],
  ]) {
    await capture(...variant, 'empty')
    await capture(...variant, 'paired')
    await capture(...variant)
    console.log('Audited', ...variant)
  }
} finally {
  await writeFile(join(out, 'results.json'), JSON.stringify(checks, null, 2))
  await browser.close()
}
if (failed) process.exitCode = 1
