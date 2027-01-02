import { createServer } from 'node:http'
import { spawn, execFileSync } from 'node:child_process'
import { once } from 'node:events'
import jsQR from 'jsqr'
import { chromium } from 'playwright-core'
import { mkdir, readFile, writeFile, unlink } from 'node:fs/promises'
import assert from 'node:assert/strict'
const provider = createServer(async (req, res) => {
  let raw = ''
  for await (const part of req) raw += part
  const { messages } = JSON.parse(raw)
  if (
    messages[0]?.content === 'Try API' &&
    (messages.length === 1 ||
      (messages.length === 3 && messages.at(-1).role === 'tool'))
  ) {
    const first = messages.length === 1
    const fn = {
      name: first ? 'edit_file' : 'run_test',
      arguments: JSON.stringify(
        first
          ? { name: 'approved.txt', before: 'original', after: 'reviewed' }
          : { name: 'unit' },
      ),
    }
    res.setHeader('Content-Type', 'text/event-stream')
    const event = {
      choices: [
        {
          delta: { tool_calls: [{ id: first ? 'one' : 'two', function: fn }] },
          finish_reason: 'tool_calls',
        },
      ],
    }
    res.end('data: ' + JSON.stringify(event) + '\n\ndata: [DONE]\n\n')
    return
  }
  res.setHeader('Content-Type', 'text/event-stream')
  res.end(
    'data: {"choices":[{"delta":{"content":"API fixture reply"},"finish_reason":"stop"}]}\n\ndata: [DONE]\n\n',
  )
})
const b = await chromium.launch({ executablePath: process.env.CHROME })
try {
  const page = await b.newPage({ viewport: { width: 1440, height: 1000 } })
  page.setDefaultTimeout(10000)
  // Exercise dictation without recording audio or contacting a speech service.
  await page.addInitScript(() => {
    // Exercise browser registration without contacting a delivery service.
    let current = null
    Object.defineProperty(Notification, 'requestPermission', {
      value: async () => 'granted',
    })
    Object.defineProperty(PushManager.prototype, 'getSubscription', {
      value: async () => current,
    })
    Object.defineProperty(PushManager.prototype, 'subscribe', {
      value: async ({ applicationServerKey }) => {
        const pair = await crypto.subtle.generateKey(
          { name: 'ECDH', namedCurve: 'P-256' },
          true,
          ['deriveBits'],
        )
        const encode = (bytes) =>
          btoa(String.fromCharCode(...bytes))
            .replaceAll('+', '-')
            .replaceAll('/', '_')
            .replaceAll('=', '')
        const keys = {
          auth: encode(crypto.getRandomValues(new Uint8Array(16))),
          p256dh: encode(
            new Uint8Array(
              await crypto.subtle.exportKey('raw', pair.publicKey),
            ),
          ),
        }
        current = {
          options: { applicationServerKey },
          unsubscribe: async () => {
            current = null
            return true
          },
          toJSON: () => ({
            endpoint: 'https://fcm.googleapis.com/fcm/send/synthetic-browser',
            keys,
          }),
        }
        return current
      },
    })
    window.SpeechRecognition = class {
      start() {
        window.recognizer = this
        this.onstart()
      }
      stop() {
        this.onresult({
          results: [{ isFinal: true, 0: { transcript: 'the tests' } }],
        })
        this.onend()
      }
      abort() {
        this.aborted = true
        this.onend()
      }
    }
  })
  const errors = []
  page.on('pageerror', (err) => {
    console.log(err.message)
    errors.push(err.message)
  })
  if (process.env.SYNAXIS_TEST_REPLICAS === '1') {
    // Dashboard socket, worker and HTTP commands use separate servers.
    await page.route(
      /^http:\/\/127\.0\.0\.1:29319\/(api|history|tasks)$/,
      async (route) => {
        const url = new URL(route.request().url())
        url.port = '29321'
        await route.fulfill({ response: await route.fetch({ url: url.href }) })
      },
    )
  }
  await page.goto('http://127.0.0.1:29319')
  await page.getByText('Saved connections').click()
  const address = page.getByLabel('Control plane URL')
  await address.fill('https://example.invalid/?token=discard')
  assert(await page.getByRole('button', { name: 'Save address' }).isDisabled())
  await address.fill('https://Example.invalid:443/')
  await address.press('Enter')
  const savedAddress = page.getByRole('link', {
    name: 'https://example.invalid',
  })
  await savedAddress.waitFor()
  await page.getByRole('heading', { name: 'Create your account' }).waitFor()
  assert.equal(await page.getByLabel('Operator key').count(), 0)
  const login = async () => {
    await page.getByLabel('Username', { exact: true }).fill('operator')
    await page
      .getByLabel('Password', { exact: true })
      .fill('fixture password only')
  }
  await login()
  await page.getByLabel('Confirm password').fill('fixture password only')
  const click = (name) =>
    page.getByRole('button', { name, exact: true }).click()
  await click('Create account')
  await page.locator('.fleet').waitFor()
  if (process.env.SYNAXIS_FIXTURE_ATLAS) {
    await click('Pair your first client')
    await page.getByLabel('New client name').waitFor()
    await page.getByText(/synaxis -client desk/).waitFor()
    provider.listen(0, '127.0.0.1')
    await once(provider, 'listening')
    await writeFile(
      process.env.SYNAXIS_FIXTURE_ATLAS + '.json',
      JSON.stringify({
        default: {
          Model: 'test-model',
          EditFiles: ['approved.txt'],
          Tests: { unit: ['/usr/bin/true'] },
          Endpoint: `http://127.0.0.1:${provider.address().port}/v1/chat/completions`,
        },
      }),
      { mode: 0o600 },
    )
    await writeFile(process.env.SYNAXIS_FIXTURE_ATLAS, 'start')
    await page
      .locator('.clients strong')
      .filter({ hasText: 'Atlas' })
      .first()
      .waitFor()
    await page.getByRole('link', { name: 'Overview', exact: true }).click()
  }
  await click('Sign out')
  await page.getByRole('heading', { name: 'Sign in' }).waitFor()
  await login()
  await click('Sign in')
  await page.locator('.fleet').getByText('Atlas').first().waitFor()
  const terminalResources = () =>
    page.evaluate(
      () =>
        performance
          .getEntriesByType('resource')
          .filter((entry) => /sessionTerminal-.*\.js$/.test(entry.name)).length,
    )
  assert.equal(await terminalResources(), 0)
  const skip = page.getByRole('link', { name: 'Skip to content' })
  await skip.focus()
  await page.keyboard.press('Enter')
  assert.equal(
    await page.evaluate(() => document.activeElement.id),
    'workspace-content',
  )
  assert.equal(await page.title(), 'Overview · Synaxis')
  await page.getByText('Getting started', { exact: true }).click()
  await page.getByText('Prepare a profile', { exact: true }).waitFor()
  await click('Save offline summary')
  await page.getByText(/Historical snapshot/).waitFor()
  await page.getByText('Dashboard layout · Default', { exact: true }).click()
  await page.getByRole('switch', { name: 'Metrics' }).click()
  await page.getByLabel('Layout name').fill('Focus')
  await click('Save layout')
  await click('Default layout')
  await page.locator('.fleet .metrics').waitFor()
  await click('Focus')
  await page.locator('.fleet .metrics').waitFor({ state: 'hidden' })
  await page.getByRole('link', { name: 'Clients', exact: true }).click()
  await page.getByRole('link', { name: 'Overview', exact: true }).click()
  await page.getByText('Dashboard layout · Focus').click()
  await click('Delete selected layout')
  await page.locator('.fleet .metrics').waitFor()
  await click('+ New session')
  const directory = page.getByLabel('Working directory', { exact: true })
  await directory.fill('/outside')
  await page.getByText(/Choose a visible folder within/).waitFor()
  assert.equal(
    await page.getByRole('button', { name: 'Start session' }).isDisabled(),
    true,
  )
  await directory.fill('')
  await click('Browse workspaces')
  await page.getByText('Clone a repository', { exact: true }).click()
  await page.getByRole('button', { name: 'Clone demo', exact: true }).waitFor()
  assert(
    !(await page.locator('body').innerText()).includes(
      'https://example.invalid/demo.git',
    ),
  )
  await page.getByRole('button', { name: /Review project/ }).click()
  await page.getByText('No matching folders.').waitFor()
  await click('Inspect Git')
  await page
    .locator('.repository strong')
    .filter({ hasText: /^main$/ })
    .waitFor()
  await click('Show tracked diff')
  await page.locator('.patch').getByText('+modified', { exact: true }).waitFor()
  await page.getByText('Independent local clone', { exact: true }).click()
  await page.getByLabel('Clone name').fill('isolated')
  await click('Create independent clone')
  await page.getByText(/Independent clone created at/).waitFor()
  await click('Refresh Git')
  await page.getByText('New worktree', { exact: true }).click()
  await page.getByRole('button', { name: /^preview · / }).click()
  await page.getByLabel('Worktree name').fill('test-task')
  await click('Create worktree')
  await click('Use new worktree')
  assert.match(
    await page.getByLabel('Working directory', { exact: true }).inputValue(),
    /Review project-test-task$/,
  )
  await click('Browse workspaces')
  await page
    .getByRole('button', { name: /Review project/ })
    .first()
    .click()
  await click('Inspect Git')
  await page.getByText('Other worktrees (1)').click()
  await click('Use worktree')
  assert.match(await directory.inputValue(), /Review project-test-task$/)
  const mainCheckout = (await directory.inputValue()).replace(/-test-task$/, '')
  await click('Bookmark in browser')
  assert.equal(
    await page
      .getByRole('button', { name: 'Structured chat' })
      .getAttribute('aria-pressed'),
    'true',
  )
  const promptField = page.getByLabel('Prompt', { exact: true })
  await promptField.fill('Review')
  await click('Dictate')
  assert.equal(await page.evaluate(() => !!window.recognizer), false)
  await click('Start microphone')
  await click('Finish dictation')
  assert.equal(await promptField.inputValue(), 'Review')
  await click('Add to draft')
  assert.equal(await promptField.inputValue(), 'Review the tests')
  await click('Start session')
  await page.locator('.focused .conversation-bar').waitFor()
  await page.getByRole('link', { name: '← Sessions' }).click()
  await page.locator('.feed strong').getByText('All tests passed.').waitFor()
  await page.getByText(/120 input tokens/).waitFor()
  const report = mainCheckout + '-test-task/report.pdf'
  const pdfPage = await b.newPage()
  await pdfPage.setContent('<p>Workspace preview</p>')
  await pdfPage.pdf({ path: report })
  await pdfPage.close()
  await page
    .locator('.chat-header')
    .getByText('Workspace', { exact: true })
    .click()
  const inspector = page.getByRole('complementary', {
    name: 'Session workspace',
  })
  await inspector.getByText('report.pdf', { exact: true }).click()
  await inspector.getByText('1 / 1', { exact: true }).waitFor()
  await inspector.getByLabel('Back to Files').click()
  await unlink(report)
  await inspector.getByLabel('Search tracked files').fill('REVIEWED')
  await inspector.getByRole('button', { name: 'Search', exact: true }).click()
  await inspector.getByText(/fixture.txt · 1/).click()
  await inspector.getByText('Save version', { exact: true }).click()
  await inspector.getByLabel('Lines (optional)').fill('1')
  await inspector.getByText('Quote lines').click()
  const workspaceComposer = page.getByLabel('Message the session')
  assert.match(await workspaceComposer.inputValue(), /fixture.txt:1.*reviewed/s)
  await page
    .locator('.chat-header')
    .getByText('Conversations', { exact: true })
    .click()
  await page.getByLabel('Search retained chats').fill('All tests passed')
  await page.locator('.desk .record').first().waitFor()
  await page.locator('.desk').getByRole('button', { name: 'Close' }).click()
  await workspaceComposer.fill('@client')
  await page
    .getByRole('group', { name: 'Context references' })
    .getByText('@client')
    .click()
  assert.match(await workspaceComposer.inputValue(), /Atlas/)
  await workspaceComposer.fill('x'.repeat(220))
  await page.getByText(/draft tokens/).waitFor()
  await workspaceComposer.fill('')
  await page
    .locator('.chat-header')
    .getByText('Workspace', { exact: true })
    .click()
  await inspector.getByText('Saved', { exact: true }).click()
  await inspector.getByText('Capture project checkpoint').click()
  await inspector.getByText('Check for changes').click()
  await inspector.getByText('No changes in readable files').waitFor()
  const checkpointFile = mainCheckout + '-test-task/fixture.txt'
  assert.equal(await readFile(checkpointFile, 'utf8'), 'reviewed\n')
  await writeFile(checkpointFile, 'temporary change\n')
  await inspector.getByText('Check for changes').click()
  await inspector.getByText('fixture.txt', { exact: true }).click()
  await inspector.getByText('Restore this hunk').click()
  await page.getByRole('button', { name: 'Restore hunk', exact: true }).click()
  await inspector.getByText('Save version', { exact: true }).waitFor()
  assert.equal(await readFile(checkpointFile, 'utf8'), 'reviewed\n')
  await inspector.getByText('Artifacts', { exact: true }).click()
  await inspector.getByText(/Block 2.html/).click()
  await inspector.getByTitle('Static artifact preview').waitFor()
  await inspector.getByText('Run interactive preview').click()
  const runOnce = page.getByText('Run once', { exact: true })
  await runOnce.click()
  // Quasar keeps the modal over the newly mounted frame during its exit transition.
  await runOnce.waitFor({ state: 'detached' })
  const demo = inspector.locator('iframe[title="Interactive artifact preview"]')
  assert.equal(await demo.getAttribute('sandbox'), 'allow-scripts')
  const answerButton = demo.contentFrame().getByRole('button', { name: 'Answer' })
  await answerButton.focus()
  await answerButton.press('Enter')
  await demo.contentFrame().getByText('42').waitFor()
  await inspector.getByText('Stop preview').click()
  await inspector.getByTitle('Static artifact preview').waitFor()
  await inspector.getByLabel('Back to Artifacts').click()
  await inspector.getByText(/Block 1.diff/).click()
  await inspector.getByText('Raw source').click()
  await inspector.getByText(/new/).first().waitFor()
  await inspector.getByRole('button', { name: 'Changes', exact: true }).click()
  await inspector.getByText('Compare checkout').click()
  await inspector.getByText('fixture.txt', { exact: true }).click()
  assert.equal(await page.locator('q-menu,q-item,q-list').count(), 0)
  await inspector.getByLabel('More file actions').click()
  await page.getByText('Copy contents', { exact: true }).waitFor()
  await page.keyboard.press('Escape')
  await inspector.getByText('Side by side').click()
  await inspector.getByText('+reviewed', { exact: true }).click()
  await inspector.getByLabel('Comment on line 1').fill('Check this value')
  if (process.env.SYNAXIS_CAPTURE_WORKSPACE)
    await page.locator('.chat-layout').screenshot({
      path: process.env.SYNAXIS_CAPTURE_WORKSPACE + 'desktop.png',
    })
  await page.setViewportSize({ width: 390, height: 844 })
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= 390))
  if (process.env.SYNAXIS_CAPTURE_WORKSPACE)
    await page
      .locator('.chat-layout')
      .screenshot({ path: process.env.SYNAXIS_CAPTURE_WORKSPACE + 'phone.png' })
  await inspector.getByText('Add to draft').click()
  await page.setViewportSize({ width: 1440, height: 1000 })
  assert.match(await workspaceComposer.inputValue(), /Check this value/)
  await workspaceComposer.fill('')
  await page.getByText('Review workspace changes').click()
  await click('Inspect Git')
  await page.getByText('synaxis/test-task', { exact: true }).first().waitFor()
  await click('Show tracked diff')
  await page.locator('.patch').getByText('+reviewed', { exact: true }).waitFor()
  assert.equal(await page.getByText('New worktree', { exact: true }).count(), 0)
  await page.getByText('Review workspace changes').click()
  assert.equal(await page.locator('.message img,.message script').count(), 0)
  assert.equal(await page.locator('.message .hljs-addition').count(), 1)
  await page.getByRole('button', { name: 'Copy code' }).first().waitFor()
  await page.getByText('Search and export', { exact: true }).click()
  await page.getByText('Save drafts', { exact: true }).click()
  await page.getByLabel('Draft passphrase').fill('private draft fixture')
  await page.getByText('Enable saving', { exact: true }).click()
  await page.getByText('Drafts unlocked', { exact: true }).waitFor()
  await workspaceComposer.fill('draft fixture secret')
  await page.waitForFunction(
    () => localStorage.getItem('synaxis.drafts.v1')?.length > 160,
  )
  assert.equal(
    await page.evaluate(() =>
      localStorage
        .getItem('synaxis.drafts.v1')
        .includes('draft fixture secret'),
    ),
    false,
  )
  await workspaceComposer.fill('')
  await page.getByLabel('Find in chat').fill('Review the tests')
  assert.equal(await page.locator('.feed article').count(), 1)
  const download = page.waitForEvent('download')
  await click('Export matches')
  const file = await download
  assert.equal(
    await readFile(await file.path(), 'utf8'),
    '[You]\nReview the tests\n',
  )
  await click('Save snapshot')
  await page
    .getByLabel('Review and remove sensitive text')
    .fill('Browser fixture redacted')
  await page.getByLabel('Snapshot passphrase').fill('browser fixture only')
  await click('Encrypt and save')
  await page.getByText(/Encrypted snapshot saved/).waitFor()
  await click('Reuse prompt')
  assert.equal(
    await page.getByLabel('Message the session').inputValue(),
    'Review the tests',
  )
  const composer = page.getByLabel('Message the session')
  await composer.fill('Explain')
  await click('Dictate')
  await click('Start microphone')
  await page.evaluate(() => window.recognizer.onerror({ error: 'not-allowed' }))
  await page.getByText(/Microphone access denied/).waitFor()
  await click('Start microphone')
  await click('Cancel dictation')
  await page.evaluate(() => window.recognizer.stop())
  assert.equal(await composer.inputValue(), 'Explain')
  await click('Dictate')
  await click('Start microphone')
  await click('Finish dictation')
  const speech = page.getByLabel('Review dictation')
  await speech.fill('界'.repeat(1400))
  assert(await page.getByRole('button', { name: 'Add to draft' }).isDisabled())
  await speech.fill('')
  assert(await page.getByRole('button', { name: 'Add to draft' }).isDisabled())
  await speech.fill('why')
  await click('Add to draft')
  assert.equal(await composer.inputValue(), 'Explain why')
  await page.getByRole('link', { name: /Open conversation/ }).click()
  await page.locator('.focused .feed').waitFor()
  const firstTurn = page.url()
  await click('Send')
  await page.getByText('The assertions passed.').waitFor()
  assert.notEqual(page.url(), firstTurn)
  assert.equal(await terminalResources(), 0)
  await page.getByRole('link', { name: '← Sessions' }).click()
  await page.locator('.session-tabs').waitFor()
  assert.equal(await page.locator('.session-tabs button').count(), 1)
  await page.locator('.feed strong').getByText('All tests passed.').waitFor()
  await page.locator('.mine').filter({ hasText: 'Explain why' }).waitFor()
  await page.locator('.mine').filter({ hasText: 'Review the tests' }).waitFor()
  await click('Dictate')
  await click('Start microphone')
  await page.getByRole('link', { name: /Open conversation/ }).click()
  await page.locator('.focused .feed').waitFor()
  assert.match(page.url(), /#sessions\/Atlas\//)
  assert.equal(
    await page.locator('.session-panel .details,.session-tabs').count(),
    0,
  )
  await click('Terminal')
  await page.locator('.focused .xterm').waitFor()
  assert.equal(await terminalResources(), 1)
  assert(await page.evaluate(() => window.recognizer.aborted))
  await page.getByRole('link', { name: '← Sessions' }).click()
  await page.locator('.session-tabs').waitFor()
  const nav = async (name) => {
    if (await page.locator('.focused .conversation-bar').isVisible())
      await page.getByRole('link', { name: '← Sessions' }).click()
    await page.getByRole('link', { name, exact: true }).click()
  }
  await nav('Approvals')
  await click('Debug')
  await click('Send reply')
  await page.getByText('No approvals waiting').waitFor()
  await page.getByText('Decision history').click()
  await page.getByText('Operator decision').waitFor()
  await nav('Clients')
  await page.getByText(/Codex 1.2.3/).waitFor()
  const setup = page.getByText('Install or update a harness')
  await setup.click()
  const choices = page.getByRole('group', { name: 'Harness setup' })
  for (const [name, command] of [
    ['Hermes', 'hermes'],
    ['Claude Code', 'claude'],
    ['Codex', 'codex'],
  ]) {
    await choices.getByRole('button', { name, exact: true }).click()
    await page.getByText(command + ' --version', { exact: true }).waitFor()
    await page.getByRole('link', { name: name + ' CLI guide' }).waitFor()
  }
  await setup.click()
  await page.getByText('Client capabilities').click()
  const diagnosticFile = page.waitForEvent('download')
  await click('Download diagnostics')
  const diagnosticText = await readFile(
    await (await diagnosticFile).path(),
    'utf8',
  )
  assert.equal(JSON.parse(diagnosticText).schema, 1)
  assert.doesNotMatch(diagnosticText, /Atlas|Review the tests/)
  await page.getByRole('table', { name: 'Harness capabilities' }).waitFor()
  await page.getByText(/Connected replica/).waitFor()
  await page.getByText('Client capabilities').click()
  const capacitySummary = page
    .locator('summary')
    .filter({ hasText: 'Session capacity' })
  await page.getByText(/Recent host usage/).click()
  await page.getByText('Sample values').click()
  await page.getByRole('columnheader', { name: 'RAM %' }).waitFor()
  await page.getByText(/Recent host usage/).click()
  await capacitySummary.click()
  await page.getByLabel('CPU warning (%)').fill('95')
  await page.getByLabel('Concurrent sessions').fill('10')
  await page.getByLabel('Sessions per profile').fill('8')
  await page.getByLabel('Client budget (USD)').fill('200')
  await page.getByLabel('Budget per profile (USD)').fill('50.25')
  await page.getByLabel('Machine group', { exact: true }).fill('builders')
  await page.getByLabel('Maintenance starts').fill('2099-01-01T10:00')
  await page.getByLabel('Maintenance ends').fill('2099-01-01T12:00')
  await click('Save capacity')
  await page.getByText('Group · builders').waitFor()
  await page.getByText(/Scheduled maintenance/).waitFor()
  await capacitySummary.getByText(/8 per profile/).waitFor()
  await page.getByText(/Session capacity .*\/ 10/).waitFor()
  await click('Drain client')
  await page.getByText(/Session capacity .*Drain/).waitFor()
  await click('Resume launches')
  assert.equal(await page.getByLabel('CPU warning (%)').inputValue(), '95')
  assert.equal(await page.getByLabel('Client budget (USD)').inputValue(), '200')
  assert.equal(
    await page.getByLabel('Budget per profile (USD)').inputValue(),
    '50.25',
  )
  await page.getByRole('button', { name: 'Drain client' }).waitFor()
  await capacitySummary.click()
  await page
    .getByText('Host resources', { exact: false })
    .or(page.getByText('HOST RESOURCES'))
    .first()
    .waitFor()
  await nav('Sessions')
  await page.getByText(/Codex on Atlas · 2 conversations/).click()
  await page
    .getByRole('button', { name: /Check release notes.*Waiting for approval/ })
    .click()
  await page.locator('.focused .xterm').waitFor()
  await page
    .locator('.focused .conversation-bar')
    .getByText('Check release notes')
    .waitFor()
  await page
    .locator('.focused .xterm-rows')
    .getByText(/Joined 01912345-aaaa-4444-bbbb-123456789012/)
    .first()
    .waitFor()
  await page.getByRole('link', { name: '← Sessions' }).click()
  await page.getByText(/Codex on Atlas · 2 conversations/).click()
  await page.getByRole('button', { name: /Fix retry logic.*Resume/ }).click()
  await page
    .locator('.focused .conversation-bar')
    .getByText('Fix retry logic')
    .waitFor()
  await page
    .locator('.focused .xterm-rows')
    .getByText(/Joined 01912345-aaaa-4444-bbbb-123456789013/)
    .first()
    .waitFor()
  await page.getByRole('link', { name: '← Sessions' }).click()
  await click('+ New session')
  await click('ext-fixture')
  await click('Terminal')
  await click('Resume conversation')
  await page.getByLabel('Conversation UUID (optional)').waitFor()
  await click('Start session')
  await page.locator('.focused .conversation-bar').waitFor()
  await page.getByRole('link', { name: '← Sessions' }).click()
  await page.locator('.session-work .xterm').waitFor()
  assert(
    (await page.locator('.session-work').boundingBox()).width >
      (await page.locator('.session-panel .details').boundingBox()).width,
  )
  await click('Record output')
  await click('Start recording')
  await page.getByText('● Stop recording').click()
  await click('Discard')
  await click('Split view')
  await page.getByLabel('Monitor session').click()
  await page.getByRole('option').first().click()
  const monitor = page.getByRole('complementary', { name: 'Read-only monitor' })
  await monitor.locator('.xterm').waitFor()
  await click('Close split')
  await monitor.waitFor({ state: 'hidden' })
  await page.getByText('Adjust limits').click()
  await page.getByLabel('CPU (%)', { exact: true }).fill('175')
  await click('Apply limit')
  await page.getByText(/175% CPU/).waitFor()
  await page.setViewportSize({ width: 390, height: 844 })
  const arrow = page.waitForRequest(
    (r) => r.url().endsWith('/api') && r.postDataJSON()?.Action === 'input',
  )
  await click('Up arrow')
  assert.equal((await arrow).postDataJSON().Input, '\x1b[A')
  await click('Fit width')
  await page.waitForFunction(
    () => document.querySelector('.xterm-screen')?.clientWidth < 390,
  )
  await page.setViewportSize({ width: 1440, height: 1000 })
  await nav('Profiles')
  await page.getByText('Link an existing profile').click()
  await page
    .getByLabel('Absolute provider directory')
    .fill('/tmp/example folder')
  await page.getByText(/-link codex work '\/tmp\/example folder'/).waitFor()
  await page
    .getByRole('button', { name: /ext-fixture · System default/ })
    .click()
  await click('Make CLI default')
  await page.getByRole('button', { name: 'Clear CLI default' }).waitFor()
  await page
    .getByRole('button', { name: /ext-fixture .*CLI default/ })
    .waitFor()
  await click('Clear CLI default')
  await page.getByRole('button', { name: 'Make CLI default' }).waitFor()
  await page.getByText('Unlink this profile').click()
  await page.getByText(/-unlink codex fixture/).waitFor()
  assert.equal(
    await page.getByRole('button', { name: 'Archive profile' }).count(),
    0,
  )
  await page.getByLabel('Profile name', { exact: true }).fill('default')
  await click('Sign in to Codex')
  await page.getByRole('link', { name: /Open Codex authorization/ }).waitFor()
  await click('Cancel sign-in')
  await page.getByLabel('Harness', { exact: true }).click()
  await page.getByRole('option', { name: 'Claude Code' }).click()
  await click('Sign in to Claude Code')
  const authorize = page.getByRole('link', {
    name: /Open Claude Code authorization/,
  })
  await authorize.waitFor()
  assert.equal(
    await authorize.getAttribute('href'),
    'https://claude.ai/oauth/authorize?fixture=sample',
  )
  await page.getByLabel('Authorization code').fill('demo-reply')
  await click('Submit code')
  await page
    .getByText('Signed in. The provider confirmed this profile is ready.')
    .waitFor()
  await click('Close')
  await page.getByText(/CLI confirmed sign-in/).waitFor()
  await page.getByLabel('Harness', { exact: true }).click()
  await page.getByRole('option', { name: 'Hermes', exact: true }).click()
  await page.getByLabel('Profile name', { exact: true }).fill('usage-test')
  await click('Create profile')
  await click('Check usage')
  await page.getByText(/Weekly · 32% used/).waitFor()
  assert.equal(await page.getByText('private provider plan').count(), 0)
  await page.getByLabel('Harness', { exact: true }).click()
  await page.getByRole('option', { name: 'Codex', exact: true }).click()
  await page.getByLabel('Profile name', { exact: true }).fill('default')
  await click('Check sign-in')
  await page.getByText(/CLI confirmed sign-in/).waitFor()
  assert.equal(await page.getByText('private status output').count(), 0)
  await page.getByLabel('Profile name', { exact: true }).fill('disposable')
  await click('Create profile')
  await click('Archive profile')
  await click('Confirm archive')
  await click('Remove archive')
  assert(
    await page
      .getByRole('button', { name: 'Permanently remove profile' })
      .isDisabled(),
  )
  await page.getByLabel('Type the archived profile name').fill('disposable')
  await click('Permanently remove profile')
  await page.getByRole('button', { name: 'Create profile' }).waitFor()
  await page.getByLabel('Profile name', { exact: true }).fill('newprofile')
  await click('Create profile')
  await click('Profile defaults')
  await click('review-mode')
  await page.getByRole('checkbox', { name: 'docs-server' }).click()
  await page.getByLabel('Profile description').fill('Code review work')
  await page.getByLabel('Preferred model').fill('review-model')
  await page.getByLabel('Default memory (MiB)').fill('2048')
  await click('Save defaults')
  await page.getByText('Code review work', { exact: true }).waitFor()
  await click('Profile defaults')
  await page
    .locator('button[aria-pressed="true"]')
    .filter({ hasText: 'review-mode' })
    .waitFor()
  await page
    .getByRole('checkbox', { name: 'docs-server', checked: true })
    .waitFor()
  await click('Cancel')
  await click('Rename profile')
  await page.getByLabel('New profile name').fill('reviewer')
  await click('Confirm rename')
  await page.getByRole('button', { name: 'reviewer', exact: true }).waitFor()
  await click('Archive profile')
  await click('Confirm archive')
  await click('Restore profile')
  await page.getByRole('button', { name: 'Rename profile' }).waitFor()
  await page.getByText('Code review work', { exact: true }).waitFor()
  await click('Prepare session')
  await page.getByLabel('Model (optional)').waitFor()
  assert.equal(
    await page.getByLabel('Model (optional)').inputValue(),
    'review-model',
  )
  assert.equal(
    await page.getByLabel('Memory (MiB)', { exact: true }).inputValue(),
    '2048',
  )
  await nav('Sessions')
  await click('+ New session')
  if (process.env.SYNAXIS_FIXTURE_ATLAS) {
    await click('Synaxis API')
    await page.getByText(/test-model · Structured chat/).waitFor()
    await writeFile(mainCheckout + '/approved.txt', 'original')
    await directory.fill(mainCheckout)
    await page.getByLabel('Prompt', { exact: true }).fill('Try API')
    await click('Start session')
    await page
      .getByText('Apply this edit to approved.txt?', { exact: true })
      .waitFor()
    await page
      .locator('.permission .patch')
      .getByText('+reviewed', { exact: true })
      .waitFor()
    await click('Apply edit')
    await click('Run tests')
    await page.getByText('API fixture reply', { exact: true }).waitFor()
    assert.equal(
      await readFile(mainCheckout + '/approved.txt', 'utf8'),
      'reviewed',
    )
    await page.getByText('Test unit passed', { exact: true }).waitFor()
    await page.getByRole('button', { name: 'Fork here' }).click()
    await page
      .getByLabel('First message on the branch')
      .fill('Branch fixture prompt')
    await click('Send on new branch')
    await page
      .locator('.feed')
      .getByText('Branch fixture prompt', { exact: true })
      .waitFor()
    await page.getByText('API fixture reply', { exact: true }).waitFor()
    assert.equal(
      await page.locator('.feed').getByText('Try API', { exact: true }).count(),
      0,
    )
    await page.getByRole('button', { name: /← Original/ }).click()
    await page.locator('.feed').getByText('Try API', { exact: true }).waitFor()
    await page.getByLabel('Message the session').waitFor()
    await page
      .locator('.chat-header')
      .getByText('Conversations', { exact: true })
      .click()
    const desk = page.locator('.desk')
    await desk.getByText('Branches', { exact: true }).click()
    await desk
      .getByText(/From [a-zA-Z0-9]{6}/)
      .first()
      .waitFor()
    await desk.getByText('Handoff', { exact: true }).click()
    await desk.getByText('Choose a client profile instead').click()
    await desk.locator('.record').first().waitFor()
    await desk.getByText('Parallel', { exact: true }).click()
    await desk.getByLabel('Shared prompt').fill('Compare API fixture')
    await desk.getByLabel('Search retained chats').fill('API fixture reply')
    await desk.locator('.record').nth(0).click()
    await desk.locator('.record').nth(1).click()
    await desk.getByText(/Review destinations · 2/).click()
    await desk.getByText('Send to 2').click()
    await desk
      .locator('.responses')
      .getByText('API fixture reply', { exact: true })
      .nth(1)
      .waitFor()
    await desk.getByRole('button', { name: 'Close' }).click()
    await page.getByRole('link', { name: '← Sessions' }).click()
    await click('+ New session')
  }
  await click('Hermes')
  await page.getByText('Structured chat').click()
  await click('Recover from snapshot')
  await page.getByLabel('Snapshot passphrase').fill('browser fixture only')
  await click('Unlock snapshot')
  await click('Add visible text to draft')
  assert.match(
    await page.getByLabel('Prompt', { exact: true }).inputValue(),
    /Browser fixture redacted/,
  )
  await page.getByLabel('Prompt', { exact: true }).fill('Read docs')
  await page.locator('.limits summary').click()
  const timeoutField = page.getByLabel('Runtime limit (minutes)')
  await timeoutField.fill('10081')
  assert(
    await page
      .getByRole('button', { name: 'Start session', exact: true })
      .isDisabled(),
  )
  await timeoutField.fill('15')
  const attachment = {
    name: 'notes.md',
    mimeType: 'text/plain',
    buffer: Buffer.from('Test notes'),
  }
  const pick = (scope) =>
    page
      .locator(scope)
      .getByLabel('Choose a text file')
      .setInputFiles(attachment)
  await pick('.launch')
  await click('Insert into prompt')
  assert.match(
    await page.getByLabel('Prompt', { exact: true }).inputValue(),
    /Read docs[\s\S]*File notes.md[\s\S]*Test notes/,
  )
  await click('Start session')
  await page.locator('.focused .conversation-bar').waitFor()
  await page.getByRole('link', { name: '← Sessions' }).click()
  await page.getByText('First reply', { exact: true }).waitFor()
  await click('Retry last prompt')
  await click('Cancel retry')
  await click('Retry last prompt')
  const retry = page.waitForRequest(
    (r) => r.url().endsWith('/api') && r.postDataJSON()?.Action === 'start',
  )
  await click('Run again')
  const request = await retry
  const retryID = (await (await request.response()).text()).trim()
  await page
    .locator('button[aria-pressed=true]')
    .filter({ hasText: retryID.slice(-4) })
    .waitFor()
  const rerun = request.postDataJSON()
  assert.equal(rerun.Tool, 'Hermes')
  assert.equal(rerun.TimeoutMinutes, 15)
  assert.equal(rerun.Parent, undefined)
  assert.match(rerun.Input, /Test notes/)
  await page.getByText('First reply', { exact: true }).waitFor()
  await page.getByLabel('Message the session').fill('Continue')
  await pick('.session-panel')
  await click('Discard file')
  assert.equal(
    await page.getByLabel('Message the session').inputValue(),
    'Continue',
  )
  await click('Send')
  await page.getByText('Second reply', { exact: true }).waitFor()
  await page.getByText('First reply', { exact: true }).waitFor()
  await page.getByRole('button', { name: 'Fork here' }).first().click()
  const context = await page.getByLabel('Fork context').inputValue()
  assert.match(context, /First reply/)
  assert.doesNotMatch(context, /Second reply/)
  await page
    .locator('.q-dialog')
    .getByRole('button', { name: 'Cancel' })
    .click()
  await page.getByRole('button', { name: 'Edit as new' }).last().click()
  assert.equal(
    await page.getByLabel('Prompt', { exact: true }).inputValue(),
    'Continue',
  )
  await nav('Sessions')
  await page
    .locator('.session-tabs button')
    .filter({ hasText: 'Hermes / default' })
    .last()
    .click()
  await page.getByRole('button', { name: 'Resume in Terminal' }).waitFor()
  const reviewRequest = page.waitForRequest(
    (r) => r.url().endsWith('/api') && r.postDataJSON()?.Open === 'interactive',
  )
  await click('Resume in Terminal')
  const terminalReview = await reviewRequest
  assert.equal(terminalReview.postDataJSON().Input, undefined)
  assert.equal((await terminalReview.response()).status(), 200)
  await page.getByRole('button', { name: 'Chat', exact: true }).first().click()
  await nav('Factory')
  await click('New workflow')
  await page.getByLabel('Workflow name').fill('Review component')
  await page.locator('.editor .q-select').first().click()
  await page.getByText('Independent review', { exact: true }).last().click()
  const map = page.getByRole('region', { name: 'Workflow map' })
  await map.getByText('Stage 1 · Parallel').waitFor()
  const cards = map.locator('.card')
  const firstTask = await cards.first().locator('span').innerText()
  await cards.first().dragTo(cards.last())
  assert.equal(await cards.last().locator('span').innerText(), firstTask)
  await cards.last().dragTo(cards.first())
  await map.getByRole('button', { name: 'Atlas', exact: true }).click()
  await map
    .getByRole('button', { name: 'Assign Atlas to task 1', exact: true })
    .click()
  await cards.first().click()
  await page.waitForFunction(
    () =>
      document.activeElement ===
      document.querySelector('.editor .step textarea'),
  )
  await page.setViewportSize({ width: 375, height: 812 })
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= 375))
  await page.setViewportSize({ width: 1440, height: 1000 })
  await page.getByRole('combobox', { name: 'Dependencies for task 3' }).click()
  await page.getByRole('option', { name: /Task 1 · Atlas/ }).click()
  await page.keyboard.press('Escape')
  await map.getByText('After tasks 1').waitFor()
  await page
    .getByRole('checkbox', {
      name: 'Skip unless a dependency publishes a commit',
    })
    .first()
    .click()
  await click('Create workflow')
  await page.locator('.task-list article').nth(2).waitFor()
  const yaml = page.waitForEvent('download')
  await click('Export YAML')
  const planPath = await (await yaml).path()
  const planText = await readFile(planPath, 'utf8')
  assert.match(planText, /version: 1/)
  assert.match(planText, /needs:/)
  assert.match(planText, /requireCommit: true/)
  assert(!planText.includes('SessionID'))
  await page.locator('input[type=file]').setInputFiles(planPath)
  await page.getByLabel('Workflow name').waitFor()
  assert.equal(
    await page.getByLabel('Workflow name').inputValue(),
    'Review component',
  )
  await click('Repeat plan once')
  assert.equal(await page.locator('.editor .step').count(), 6)
  await click('Clear custom dependencies')
  await page.getByRole('button', { name: 'Move down' }).first().click()
  assert.match(
    await page.getByLabel('Instructions', { exact: true }).first().inputValue(),
    /coverage/,
  )
  await page
    .locator('.editor')
    .getByRole('button', { name: 'Cancel', exact: true })
    .click()
  await page.getByText('Extend workflow', { exact: true }).click()
  await page.getByRole('combobox', { name: 'Follow-up client' }).click()
  await page.getByRole('option', { name: 'Atlas', exact: true }).click()
  await page
    .getByLabel('Follow-up instructions')
    .fill('Prepare release handover')
  await click('Append stage')
  await page.locator('.task-list article').nth(3).waitFor()
  await click('Pause workflow')
  await page.getByRole('button', { name: 'Resume workflow' }).waitFor()
  assert(
    await page
      .getByRole('button', { name: 'Approve', exact: true })
      .first()
      .isDisabled(),
  )
  await click('Resume workflow')
  await page.getByRole('button', { name: 'Pause workflow' }).waitFor()
  await nav('Inbox')
  await page.locator('.task-row.unread').nth(1).waitFor()
  await click('Mark visible read')
  assert.equal(await page.locator('.task-row.unread').count(), 0)
  await nav('Factory')
  await click('Cancel remaining work')
  await click('Confirm cancellation')
  await page.getByText(/Review component · Active/).waitFor({ state: 'hidden' })
  await nav('Delegations')
  await click('New task')
  await click('Assign to Atlas Online')
  await page.getByLabel('Task description').fill('Scheduled fixture')
  await page.getByText('Schedule runs').click()
  if (process.env.SYNAXIS_TEST_REPLICAS === '1') {
    await page
      .getByRole('combobox', { name: 'Additional eligible clients' })
      .click()
    await page.getByRole('option', { name: 'Zephyr', exact: true }).click()
    await page.keyboard.press('Escape')
  }
  await page.getByLabel('Local start time').fill('2099-01-02T12:00')
  await page.getByLabel('Maximum delay (minutes)').fill('20')
  await page.getByRole('combobox', { name: 'Queue priority' }).click()
  await page.getByRole('option', { name: 'High', exact: true }).click()
  await page.getByLabel('Maximum host CPU (%)').fill('75')
  await page.getByLabel('Minimum available RAM (MiB)').fill('512')
  await page
    .getByRole('combobox', { name: 'Workflow digest (optional)' })
    .click()
  await page.getByRole('option', { name: /Review component/ }).click()
  await page.getByText('Retry one rate-limited failure').click()
  await page.getByLabel('Total runs').fill('3')
  await click('Schedule 3 runs')
  await page.getByText(/Run 3 of 3/).waitFor()
  if (process.env.SYNAXIS_TEST_REPLICAS === '1')
    await page
      .getByText(/Eligible machines Atlas, Zephyr/)
      .first()
      .waitFor()
  await page
    .getByText(/One rate-limit retry allowed/)
    .first()
    .waitFor()
  await page
    .getByText(/Workflow digest · Review component/)
    .first()
    .waitFor()
  await page
    .getByText(/Available RAM ≥ 512 MiB/)
    .first()
    .waitFor()
  await page
    .getByText(/High priority/)
    .first()
    .waitFor()
  await page
    .getByText(/Dispatch by/)
    .first()
    .waitFor()
  await page
    .getByRole('button', { name: 'Cancel remaining runs' })
    .first()
    .click()
  await page
    .getByRole('button', { name: 'Cancel scheduled run' })
    .first()
    .waitFor({ state: 'hidden' })
  await click('New task')
  await page.getByLabel('Task description').fill('Check the release notes')
  const assigned = page.waitForResponse(
    (r) =>
      r.url().endsWith('/tasks') &&
      r.request().postDataJSON()?.Action === 'propose',
  )
  await click('Assign task')
  const assignedID = (await (await assigned).json()).ID
  const agentTask = async (Action, Description) => {
    const response = await page.request.post(
      'http://127.0.0.1:29319/tasks/Atlas',
      {
        headers: { Authorization: 'Bearer test-only-mcp-1234567890123' },
        data: { Action, Description, ID: assignedID },
      },
    )
    assert.equal(response.status(), 200)
    return response.json()
  }
  await agentTask('claim')
  await agentTask('message', 'Checking published artifacts')
  await nav('Overview')
  await page
    .locator('.inbox-row')
    .filter({ hasText: 'Check the release notes' })
    .first()
    .click()
  await page
    .getByText('Checking published artifacts', { exact: true })
    .waitFor()
  await page.getByLabel('Message participants').fill('Include mobile')
  await click('Post message')
  await nav('Delegations')
  await page.getByText('Include mobile', { exact: true }).waitFor()
  assert.equal(
    (await agentTask('list')).Tasks.find(
      (t) => t.ID === assignedID,
    ).Messages.at(-1).Text,
    'Include mobile',
  )
  await nav('Sessions')
  await click('+ New session')
  await click('Claude Code')
  await page.getByText('Structured chat').click()
  await page.locator('.model-options summary').click()
  await click('fixture-model')
  assert.equal(
    await page.getByLabel('Model (optional)').inputValue(),
    'fixture-model',
  )
  await click('xhigh')
  await page.getByText('Review Claude permission requests').click()
  const png = await page.evaluate(
    () => document.createElement('canvas').toDataURL().split(',')[1],
  )
  await page.getByLabel('Choose an image').setInputFiles([
    {
      name: 'demo.png',
      mimeType: 'image/png',
      buffer: Buffer.from(png, 'base64'),
    },
    {
      name: 'extra.md',
      mimeType: 'text/plain',
      buffer: Buffer.from('hello fixture'),
    },
  ])
  await page.getByAltText('Prepared image attachment').waitFor()
  await page.getByLabel('Prompt', { exact: true }).fill('Run tests')
  await click('Start session')
  await page.locator('.focused .conversation-bar').waitFor()
  await page.getByRole('link', { name: '← Sessions' }).click()
  await page.getByText('Permission requested · Bash').waitFor()
  await page.getByText('Waiting for review', { exact: true }).waitFor()
  await page.locator('.chat-header').getByText(/42%/).waitFor()
  await page.getByText('1 active task').waitFor()
  await page
    .locator('.q-notification')
    .filter({ hasText: 'Tool permission requested' })
    .getByText('Review', { exact: true })
    .click()
  await page.getByRole('heading', { name: 'Approvals', exact: true }).waitFor()
  await nav('Sessions')
  await page.setViewportSize({ width: 375, height: 810 })
  await click('Review decisions · 1')
  const bashRequest = page
    .locator('section.permission:visible')
    .filter({ hasText: 'Permission requested · Bash' })
  await bashRequest.getByText(/s left/).waitFor()
  await bashRequest.getByRole('button', { name: 'Allow once' }).click()
  await page.getByRole('heading', { name: 'Approvals', exact: true }).waitFor()
  const editRequest = page.locator('section.permission').filter({
    has: page.getByRole('heading', { name: 'Permission requested · Edit' }),
  })
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= 375))
  await editRequest.getByRole('button', { name: 'Deny' }).click()
  await editRequest.waitFor({ state: 'hidden' })
  await page.setViewportSize({ width: 1440, height: 1000 })
  await nav('Sessions')
  await page.getByText('Decisions received', { exact: true }).waitFor()
  await page.getByRole('button', { name: 'Slash commands' }).click()
  const menu = page.locator('.slash-list')
  await menu.getByText('/project:check').waitFor()
  assert.equal(await menu.getByText('/exit').count(), 0)
  await menu.getByText('/model', { exact: true }).click()
  await menu.getByText('/model default').click()
  await page.getByText('Default · next').waitFor()
  await page.getByRole('button', { name: 'Edit as new' }).last().click()
  const review = page.getByRole('switch', {
    name: 'Review Claude permission requests',
  })
  await review.waitFor()
  assert.equal(await review.getAttribute('aria-checked'), 'true')
  await nav('Projects')
  const remote = process.env.SYNAXIS_TEST_REPLICAS === '1'
  if (remote) {
    await writeFile(process.env.SYNAXIS_FIXTURE_START, '')
    await nav('Clients')
    await page.getByText('Zephyr', { exact: true }).first().waitFor()
    await nav('Projects')
  }
  await click('New project')
  await page.getByLabel('Project name').fill('Release pilot')
  await page.getByLabel('Project goal').fill('Review deployment')
  await page.getByLabel('Budget target (USD)').fill('20')
  await page.getByText('Block new workflow work at target').click()
  await click('Add role')
  await page.getByLabel('Role', { exact: true }).fill('Reviewer')
  await directory.fill(mainCheckout)
  await click('Save project')
  await click('Edit project')
  await page.getByLabel('Project goal').fill('Check staged deployment')
  await click('Save project')
  await click('Edit project')
  await page.getByText('Previous project instructions').click()
  await click('Restore into draft')
  assert.equal(
    await page.getByLabel('Project goal').inputValue(),
    'Review deployment',
  )
  await click('Save project')
  const attachments = page.locator('.project-files')
  await attachments.locator('summary').click()
  const content = Buffer.from([0, 127, 255, 42])
  await attachments.locator('input').setInputFiles({
    name: 'fixture.bin',
    mimeType: 'application/octet-stream',
    buffer: content,
  })
  await click('Upload file')
  const binary = page.waitForEvent('download')
  await attachments.getByText('Download', { exact: true }).click()
  assert.deepEqual(await readFile(await (await binary).path()), content)
  await click('Remove file')
  await click('Delete permanently')
  await attachments.getByText(/No files yet/).waitFor()
  await attachments.locator('summary').click()
  await page.getByText(/Project notes · 0/).click()
  await click('Add project note')
  await page.getByLabel('Note title').fill('Acceptance')
  await page.getByLabel('Choose project text file').setInputFiles({
    name: 'acceptance.txt',
    mimeType: 'text/plain',
    buffer: Buffer.from('Check mobile layout'),
  })
  await page.waitForFunction(
    () =>
      document.querySelector('textarea[aria-label="Note text"]')?.value ===
      'Check mobile layout',
  )
  await click('Save note')
  await page.getByText('Acceptance', { exact: true }).click()
  const noteDownload = page.waitForEvent('download')
  await click('Download revision')
  assert.equal(
    await readFile(await (await noteDownload).path(), 'utf8'),
    'Check mobile layout',
  )
  await click('Revise note')
  await page.getByLabel('Note text').fill('Check both layouts')
  await click('Save revision')
  await page.getByText('Revision 2', { exact: true }).waitFor()
  await page.getByRole('button', { name: 'Plan workflow' }).waitFor()
  await nav('Sessions')
  await click('+ New session')
  await page.getByText('Load project role').click()
  await page.getByRole('button', { name: /Release pilot · Reviewer/ }).click()
  assert.equal(
    await page.getByLabel('Prompt', { exact: true }).inputValue(),
    'Review deployment',
  )
  await page
    .getByRole('group', { name: 'Recent workspaces' })
    .getByRole('button', { name: /work$/ })
    .click()
  assert.match(await directory.inputValue(), /work$/)
  await nav('Projects')
  await click('Plan workflow')
  await page.getByLabel('Append note revision').first().click()
  await page.getByRole('option', { name: 'Acceptance · v1' }).click()
  assert.match(
    await page.getByLabel('Instructions', { exact: true }).first().inputValue(),
    /Check mobile layout/,
  )
  await page.getByLabel('Workflow name').waitFor()
  assert.equal(
    await page.getByLabel('Workflow name').inputValue(),
    'Release pilot',
  )
  if (remote) {
    await page.getByLabel('Destination client', { exact: true }).nth(1).click()
    await page.getByRole('option', { name: 'Zephyr', exact: true }).click()
  }
  await click('Create workflow')
  await page.getByText('Release pilot · Active').waitFor()
  const overview = page.getByRole('region', { name: 'Workflow operations' })
  await overview.getByText(/Waiting for stage 1 · Atlas/).waitFor()
  await page.getByText(/Launch defaults · Reviewer/).waitFor()
  await click('Approve')
  await click('Configure run')
  const runStage = async (suffix, reply) => {
    await page.getByText('Use one-shot options').waitFor()
    const second = remote && suffix === 'independent-review'
    const checkout = second
      ? process.env.SYNAXIS_FIXTURE_REVIEW_REPO
      : mainCheckout
    if (second) {
      assert.equal(await directory.inputValue(), '')
      await directory.fill(checkout)
    }
    assert.equal(await directory.inputValue(), checkout)
    await click('Inspect Git')
    await page.getByText('New worktree', { exact: true }).click()
    await page.getByLabel('Worktree name').fill(suffix)
    if (suffix === 'independent-review')
      await page.getByText(/Published result · Ready to review/).waitFor()
    await click('Create worktree')
    await click('Use new worktree')
    assert.equal(await directory.inputValue(), checkout + '-' + suffix)
    if (suffix === 'independent-review')
      await page.getByText(/Required commit ·/).waitFor()
    const toggle = page.getByRole('switch', { name: 'Use one-shot options' })
    if ((await toggle.getAttribute('aria-checked')) !== 'true')
      await toggle.click()
    await click(second ? 'Run task on Zephyr' : 'Run task on Atlas')
    await page.getByText(reply, { exact: true }).waitFor()
    await nav('Factory')
    await page.getByLabel('Summary to share with requester').waitFor()
  }
  await runStage('dry-run', 'Dry run complete')
  await click('Return to inbox')
  await overview.getByText(/1 previous/).waitFor()
  await overview.locator('summary').first().click()
  await overview.getByText(/Attempt 1 · Returned before publication/).click()
  await overview
    .getByRole('button', { name: 'Open previous session' })
    .waitFor()
  await click('Configure run')
  await runStage('implementation', 'Implementation committed')
  await page
    .getByLabel('Summary to share with requester')
    .fill('Ready to review')
  await click('Inspect Git')
  await click('Show committed stage diff')
  await page
    .locator('.patch')
    .getByText('+committed stage', { exact: true })
    .waitFor()
  await click('Publish with commit')
  await page.getByText(/Published commit · synaxis\/implementation/).waitFor()
  await click('Approve')
  await click('Configure run')
  await runStage('independent-review', 'Verified published commit')
  await overview.getByText(/of 3 linked runs/).waitFor()
  const summaryDownload = page.waitForEvent('download')
  await click('Download workflow summary')
  const summary = await readFile(await (await summaryDownload).path(), 'utf8')
  assert.match(summary, /Ready to review/)
  assert.match(summary, /Previous attempts 1/)
  assert.ok(!summary.includes(mainCheckout))
  await overview.getByText(/Workflow decisions/).click()
  await overview.getByText(/Stage 1 · Atlas · approve/).waitFor()
  await overview.locator('summary').first().click()
  await overview.getByText(/Ready to review/).waitFor()
  await page.setViewportSize({ width: 390, height: 844 })
  assert.ok(
    await overview.evaluate(
      (el) => el.scrollWidth <= el.clientWidth && el.clientWidth <= innerWidth,
    ),
  )
  await page.setViewportSize({ width: 1440, height: 1000 })
  await page.getByLabel('Summary to share with requester').fill('Reviewed')
  await click('Publish result')
  await nav('Projects')
  await page.getByRole('button', { name: 'Release pilot · 2/2' }).waitFor()
  await page.getByText(/Project notes · 1/).click()
  await click('Add project note')
  await page.getByLabel('Note title').fill('Implementation report')
  await page.getByRole('combobox', { name: 'Import published result' }).click()
  await page.getByRole('option', { name: /Stage 1 · Atlas/ }).click()
  await click('Save note')
  await page.getByText('Implementation report', { exact: true }).click()
  await page.getByText(/Source commit · synaxis\/implementation/).waitFor()
  await page.getByText(/Workflow decisions ·/).click()
  await page
    .getByText(/Result published ·/)
    .first()
    .waitFor()
  const spend = page.getByRole('group', { name: 'Project spending' })
  await spend.getByText(/New approvals, claims and launches/).waitFor()
  await spend.getByText('0 of 3 linked runs priced').waitFor()
  await spend.getByText('No prices available for linked runs.').waitFor()
  await nav('Settings')
  await page.getByText('Add a dashboard account').click()
  await page.getByLabel('New username').fill('observer')
  await page.getByLabel('New account password').fill('testing viewer fixture')
  await click('Create dashboard account')
  const viewerPage = await b.newPage()
  viewerPage.setDefaultTimeout(10000)
  await viewerPage.goto(
    process.env.SYNAXIS_TEST_REPLICAS === '1'
      ? 'http://127.0.0.1:29320'
      : 'http://127.0.0.1:29319',
  )
  await viewerPage.getByLabel('Username', { exact: true }).fill('observer')
  await viewerPage
    .getByLabel('Password', { exact: true })
    .fill('testing viewer fixture')
  await viewerPage.getByRole('button', { name: 'Sign in', exact: true }).click()
  await viewerPage
    .locator('header')
    .getByText('viewer', { exact: true })
    .waitFor()
  await click('Remove observer')
  await click('Confirm account removal')
  await page
    .getByRole('button', { name: 'Remove observer' })
    .waitFor({ state: 'hidden' })
  await viewerPage
    .getByText('Synaxis session expired')
    .waitFor({ timeout: 18000 })
  assert.equal(await viewerPage.locator('.workspace').count(), 0)
  await viewerPage
    .locator('.access-notice')
    .getByRole('button', { name: 'Refresh' })
    .click()
  await viewerPage
    .getByRole('heading', { name: 'Sign in' })
    .waitFor({ timeout: 18000 })
  await viewerPage.close()
  await page.getByText('Issue a read-only API key').click()
  await page.getByLabel('Key name', { exact: true }).fill('reporting')
  await click('Issue API key')
  await page
    .getByText('Save this key now. It will not be shown again.')
    .waitFor()
  await click('Hide key')
  await click('Remove reporting')
  await click('Confirm key revocation')
  await page
    .getByRole('button', { name: 'Remove reporting' })
    .waitFor({ state: 'hidden' })
  const historyURL = 'http://127.0.0.1:29319/history'
  // Supply a deterministic price for each of the three linked CLI runs.
  await page.route(historyURL, async (route) => {
    const url = new URL(historyURL)
    if (process.env.SYNAXIS_TEST_REPLICAS === '1') url.port = '29321'
    const response = await route.fetch({ url: url.href })
    const json = await response.json()
    for (const row of Object.values(json).flat()) row.Usage = { USD: 6 }
    await route.fulfill({ response, json })
  })
  const warnings = page.getByText('Project budget warnings', { exact: true })
  const mute = page.getByText('Mute scheduled hours', { exact: true })
  await mute.click()
  const start = page.getByLabel('Mute from')
  const end = page.getByLabel('Resume at')
  assert.equal(await start.inputValue(), '22:00')
  await end.fill('22:00')
  await page
    .getByText('Choose two different times to start muting alerts.')
    .waitFor()
  await end.fill('07:00')
  await mute.click()
  await warnings.click()
  const notice = page
    .locator('.q-notification')
    .filter({ hasText: 'Release pilot · Approaching target (90%)' })
  await notice.getByText('Review project', { exact: true }).click()
  await spend.getByText(/3 of 3 linked runs priced/).waitFor()
  await page.unroute(historyURL)
  await nav('Settings')
  await warnings.click()
  await nav('Projects')
  await spend.getByText(/New approvals, claims and launches/).waitFor()
  await spend.getByText('0 of 3 linked runs priced').waitFor()
  await page.keyboard.press('Control+k')
  const search = page.getByRole('combobox', { name: 'Search workspace' })
  await page.getByText('Help with Projects').click()
  await page.getByText(/Start with a repository on a paired client/).waitFor()
  await search.fill('pair a machine')
  await page.getByRole('option', { name: /Clients.*Pair a machine/ }).waitFor()
  await search.fill('sign in')
  await page
    .getByRole('option', { name: /Profiles.*Sign in to a harness/ })
    .waitFor()
  await search.fill('workflow pilot')
  await search.press('Enter')
  await overview.getByText(/Complete · 2 of 2 completed/).waitFor()
  await click('Search')
  await search.fill('project release')
  await search.press('Enter')
  assert.equal(
    await page.getByLabel('Find projects').inputValue(),
    'Release pilot',
  )
  await nav('Analytics')
  await page
    .locator('.analytics article')
    .filter({ hasText: 'Hermes' })
    .getByText(/0.0750 USD estimated/)
    .waitFor()
  await page.getByLabel('Group by').click()
  await page.getByRole('option', { name: 'Client', exact: true }).click()
  await page
    .locator('.analytics article')
    .getByText('Atlas', { exact: true })
    .waitFor()
  await page.setViewportSize({ width: 375, height: 810 })
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= 375))
  await click('Search')
  await search.fill('no such destination')
  await page.getByText(/No matches. Try a client/).waitFor()
  await search.fill('session Atlas Codex')
  await search.press('ArrowDown')
  assert.equal(
    await search.getAttribute('aria-activedescendant'),
    'destination-1',
  )
  await search.press('Escape')
  await page.locator('.more').click()
  await page.waitForFunction(() =>
    document.activeElement?.textContent.includes('Projects'),
  )
  await page.keyboard.press('Escape')
  assert.equal(
    await page.locator('.more').getAttribute('aria-expanded'),
    'false',
  )
  await page.locator('.more').click()
  // Simulate retained provider results without sending any external alerts.
  await page.route(historyURL, async (route) => {
    const url = new URL(historyURL)
    if (process.env.SYNAXIS_TEST_REPLICAS === '1') url.port = '29321'
    const response = await route.fetch({ url: url.href })
    const json = await response.json()
    const row = Object.values(json).flat()[0]
    Object.assign(row, {
      Alert: 'sent',
      Attempts: 2,
      AlertLog: [
        { Number: 1, At: row.FirstSeen, Outcome: 'retry' },
        { Number: 2, At: row.FirstSeen, Outcome: 'sent' },
      ],
    })
    await route.fulfill({ response, json })
  })
  await nav('History')
  await click('Local snapshots')
  await page.getByLabel('Snapshot passphrase').fill('browser fixture only')
  await click('Unlock snapshot')
  await page.getByText('Browser fixture redacted').waitFor()
  await page.getByLabel('Find lines').fill('missing')
  await page.getByText('No matching lines.').waitFor()
  await click('Delete snapshot')
  await click('Confirm permanent deletion')
  await page.getByText('No saved snapshots in this browser.').waitFor()
  await click('Close snapshots')
  await click('Refresh history')
  await click('Accepted · 1')
  const results = page.locator('.history > details > summary')
  assert.equal(await results.count(), 1)
  await results.first().click()
  const attempts = page.getByRole('list', {
    name: 'Exit alert delivery attempts',
  })
  await attempts.getByText(/Retry scheduled/).waitFor()
  await attempts.getByText(/Accepted by provider/).waitFor()
  await results.first().click()
  await click('Clear delivery filter')
  await page.unroute(historyURL)
  await page.locator('.history > details > summary').first().waitFor()
  const usage = page.locator('.history aside')
  await usage.getByText(/135 input tokens · 43 output tokens/).waitFor()
  await usage.getByText(/0.0750 USD estimated/).waitFor()
  await page.getByLabel('Search sessions or paths').fill('unknown-profile')
  await usage.waitFor({ state: 'hidden' })
  await page.getByLabel('Search sessions or paths').fill('')
  await usage.waitFor()
  await page.locator('.history > details > summary').first().click()
  await click('Organize session')
  await page.getByLabel('Session title').fill('Release check')
  await page.getByLabel('Session group', { exact: true }).fill('release-checks')
  await page.getByLabel('Tags', { exact: true }).fill('release, ui')
  await page.getByText('Pin', { exact: true }).click()
  await click('Save details')
  await page
    .locator('.history > details > summary')
    .filter({ hasText: 'Release check' })
    .waitFor()
  await page.getByRole('combobox', { name: 'Filter by session group' }).click()
  await page.getByRole('option', { name: 'release-checks' }).click()
  assert.equal(await page.locator('.history > details > summary').count(), 1)
  await page.locator('.history .q-field__focusable-action').first().click()
  await click('Pinned')
  assert.equal(await page.locator('.history > details > summary').count(), 1)
  for (const label of [
    'Projects',
    'Approvals',
    'Factory',
    'Analytics',
    'Profiles',
    'Settings',
    'Supervision',
    'History',
  ]) {
    await page.locator('.more').click()
    await nav(label)
    await page
      .getByRole('heading', {
        level: 1,
        name: label === 'History' ? 'Session history' : label,
        exact: true,
      })
      .waitFor()
    await page.evaluate(
      () => new Promise((resolve) => requestAnimationFrame(() => resolve())),
    )
    assert(
      await page.evaluate(() => document.documentElement.scrollWidth <= 375),
      label + ' overflows mobile width',
    )
  }
  await page.locator('.more').click()
  await nav('Settings')
  const qrButton = page.getByRole('button', { name: 'Show QR code' })
  assert(await qrButton.isDisabled())
  const phoneUrl = page.getByLabel('Phone connection URL')
  await phoneUrl.fill('http://control-plane.local:8080/')
  await qrButton.click()
  const qrImage = page.getByAltText('Scan to open the control plane')
  const pixels = await qrImage.evaluate(async (img) => {
    await img.decode()
    const canvas = document.createElement('canvas')
    canvas.width = img.naturalWidth
    canvas.height = img.naturalHeight
    const ctx = canvas.getContext('2d')
    ctx.drawImage(img, 0, 0)
    return {
      width: canvas.width,
      height: canvas.height,
      data: Array.from(
        ctx.getImageData(0, 0, canvas.width, canvas.height).data,
      ),
    }
  })
  assert.equal(
    jsQR(Uint8ClampedArray.from(pixels.data), pixels.width, pixels.height)
      ?.data,
    'http://control-plane.local:8080',
  )
  await phoneUrl.fill('http://control-plane.local:8080/?token=discard')
  await qrImage.waitFor({ state: 'hidden' })
  assert(await qrButton.isDisabled())
  const paths = await page.evaluate(async () => {
    await navigator.serviceWorker.ready
    const name = (await caches.keys()).find((k) =>
      k.startsWith('synaxis-shell'),
    )
    return (await (await caches.open(name)).keys()).map(
      (r) => new URL(r.url).pathname,
    )
  })
  assert(
    paths.every(
      (p) =>
        p === '/' ||
        p.startsWith('/assets/') ||
        [
          '/synaxis.svg',
          '/icon-192.png',
          '/icon-512.png',
          '/manifest.webmanifest',
        ].includes(p),
    ),
  )
  await page.setViewportSize({ width: 1440, height: 1000 })
  await nav('Clients')
  if (process.env.SYNAXIS_FIXTURE_BINARY) {
    const url =
      process.env.SYNAXIS_TEST_REPLICAS === '1'
        ? 'http://127.0.0.1:29320'
        : 'http://127.0.0.1:29319'
    const proc = spawn(
      process.env.SYNAXIS_FIXTURE_BINARY,
      ['-client', 'Lyra', '-server', url],
      {
        env: {
          HOME: process.env.SYNAXIS_FIXTURE_PAIR_HOME,
          PATH:
            process.env.SYNAXIS_FIXTURE_BINARY.replace(/native$/, '') +
            ':/bin:/usr/bin',
        },
      },
    )
    let output = ''
    proc.stderr.on('data', (v) => (output += v))
    try {
      const pairing = page.getByRole('region', { name: 'Client pairing' })
      await pairing.getByText('Pair a client', { exact: true }).click()
      await pairing.getByText(/synaxis -client desk/).waitFor()
      const newName = pairing.getByLabel('New client name')
      await newName.fill('Atlas')
      await pairing.getByText(/This name is in use/).waitFor()
      await newName.fill('desk')
      await pairing.getByText('Start at login on macOS or Linux').click()
      await pairing.getByText(/synaxis -service install -client desk/).waitFor()
      await pairing.getByRole('button', { name: 'Approve Lyra' }).waitFor()
      const code = await pairing.locator('article code').innerText()
      assert.ok(output.includes(code))
      await click('Approve Lyra')
      await page
        .locator('.clients strong')
        .filter({ hasText: 'Lyra' })
        .first()
        .waitFor()
      await pairing.getByText(/Paired clients/).click()
      await click('Revoke Lyra')
      await click('Confirm revoke Lyra')
      await pairing.getByText(/Paired clients/).waitFor({ state: 'hidden' })
      await page
        .locator('.clients section')
        .filter({ hasText: 'Lyra' })
        .getByText('Offline', { exact: true })
        .waitFor()
    } finally {
      if (proc.exitCode === null && proc.signalCode === null) {
        const done = once(proc, 'exit')
        proc.kill()
        await done
      }
    }
  }
  if (process.env.SYNAXIS_FIXTURE_BINARY) {
    const binary = process.env.SYNAXIS_FIXTURE_BINARY
    const folder = binary.replace(/native$/, 'work/Scan example')
    await mkdir(folder + '/.codex', { recursive: true })
    await mkdir(folder + '/.claude', { recursive: true })
    await writeFile(
      folder + '/README.md',
      '# Scan example\n\nThis is a sample README description.',
    )
    const scan = () =>
      execFileSync(
        binary,
        [
          'scan',
          '-client',
          'Atlas',
          '-server',
          'http://127.0.0.1:29319',
          folder,
        ],
        {
          encoding: 'utf8',
          env: {
            PATH: '/usr/bin:/bin',
            SYNAXIS_KEY: 'test-only-client-123456789',
          },
        },
      )
    await nav('Projects')
    await click('New project')
    await page.getByText('Import existing projects from a machine').click()
    const atlas = page
      .locator('.import-help')
      .getByRole('button', { name: 'Atlas', exact: true })
    if (await atlas.count()) await atlas.click()
    assert.match(scan(), /1 added/)
    await page.getByRole('button', { name: /^Open Scan example/ }).click()
    await page
      .getByText('This is a sample README description.', { exact: true })
      .waitFor()
    await click('Edit project')
    await page.getByLabel('Project name').fill('Imported fixture')
    await click('Save project')
    await page.getByRole('heading', { name: 'Imported fixture' }).waitFor()
    assert.match(scan(), /1 unchanged/)
    await mkdir(folder + '/.hermes')
    assert.match(scan(), /1 refreshed/)
    await page
      .locator('.project-row')
      .filter({ hasText: 'Imported fixture' })
      .waitFor()
    await page.getByLabel('Find projects').fill('Hermes')
    await page
      .locator('.project-row')
      .filter({ hasText: 'Imported fixture' })
      .click()
    await click('Edit project')
    await page
      .locator('summary')
      .filter({ hasText: 'Project instructions and team' })
      .click()
    await click('Add Hermes')
    await click('Save project')
    await page.getByRole('heading', { name: 'Imported fixture' }).waitFor()
    assert.match(scan(), /1 unchanged/)
    await click('Draft description')
    await click('Run with Codex · default on Atlas')
    const suggestion = page.getByLabel('Suggested description')
    await suggestion.waitFor()
    assert.equal(
      await suggestion.inputValue(),
      'A fixture for testing imported project summaries.',
    )
    await suggestion.fill('An operator-approved description.')
    await click('Save description')
    await page
      .getByText('An operator-approved description.', { exact: true })
      .waitFor()
    await nav('Clients')
  }
  await page.setViewportSize({ width: 1440, height: 1000 })
  await nav('Settings')
  await click('Set up authenticator')
  await page.getByAltText('Authenticator setup code').waitFor()
  await page.getByText('I saved my recovery code').click()
  await page
    .getByRole('button', { name: 'Cancel', exact: true })
    .first()
    .click()
  await click('Change password')
  await page
    .getByLabel('Current password', { exact: true })
    .fill('fixture password only')
  await page
    .getByLabel('New password', { exact: true })
    .fill('rotated fixture password')
  await page
    .getByLabel('Repeat new password', { exact: true })
    .fill('rotated fixture password')
  await click('Change and sign out')
  await page.getByRole('heading', { name: 'Sign in' }).waitFor()
  await page.getByLabel('Username', { exact: true }).fill('operator')
  await page
    .getByLabel('Password', { exact: true })
    .fill('rotated fixture password')
  await click('Sign in')
  await page.locator('.settings-page').waitFor()
  await click('View activity')
  const activity = page.getByRole('list', { name: 'Recent account activity' })
  await activity.getByText('Owner password changed').waitFor()
  await click('Sign out all devices')
  await page.getByRole('button', { name: 'Confirm sign-out' }).waitFor()
  await page.getByRole('button', { name: 'Cancel', exact: true }).click()
  await click('Enable Web Push')
  await page.getByText('1 registered browser · On here').waitFor()
  await page.getByText('Browsers and delivery history').click()
  await page.getByText(/This browser · /).waitFor()
  await page.getByText('Browsers and delivery history').click()
  await click('Disable on this browser')
  await page.getByText('0 registered browsers · Off here').waitFor()
  await click('Enable Web Push')
  await click('Remove all browsers')
  await click('Confirm removal')
  await page.getByText('0 registered browsers · Off here').waitFor()
  // Simulate the origin-bound message port supplied by the Android WebView.
  await page.evaluate(() => {
    const channel = new MessageChannel()
    window.androidAlerts = channel.port1
    window.androidAlerts.onmessage = ({ data }) => {
      if (data === 'poll:status' || data === 'poll:stop')
        window.androidAlerts.postMessage('poll:off')
      else if (
        data.startsWith('poll:{') &&
        JSON.parse(data.slice(5)).key.startsWith('mobile_')
      )
        window.androidAlerts.postMessage('poll:on')
    }
    dispatchEvent(
      new MessageEvent('message', {
        data: 'synaxis-notifications',
        ports: [channel.port2],
      }),
    )
    window.androidAlerts.postMessage('https://example.invalid/')
    window.androidAlerts.postMessage('clients')
  })
  await page.waitForURL('**/#clients')
  await page.evaluate(() => window.androidAlerts.postMessage('settings'))
  await page.waitForTimeout(50)
  assert.equal(new URL(page.url()).hash, '#clients')
  await nav('Settings')
  await click('Enable background checks')
  await click('Stop background checks')
  await page.getByRole('button', { name: 'Enable background checks' }).waitFor()
  await page.context().setOffline(true)
  await page.reload()
  await page.getByRole('heading', { name: 'Connection unavailable' }).waitFor()
  const saved = page.getByRole('complementary', { name: 'Offline summary' })
  await saved.getByText(/Historical snapshot/).waitFor()
  assert.ok(!(await saved.innerText()).includes('Atlas'))
  await click('Delete offline summary')
  await saved.waitFor({ state: 'hidden' })
  await page.getByText('Saved connections').click()
  await savedAddress.waitFor()
  await click('Remove https://example.invalid')
  await savedAddress.waitFor({ state: 'hidden' })
  await page.reload()
  await page.getByRole('heading', { name: 'Connection unavailable' }).waitFor()
  assert.equal(await saved.count(), 0)
  assert.deepEqual(errors, [])
  console.log('Dashboard smoke test passed')
} finally {
  provider.close()
  await b.close()
}
