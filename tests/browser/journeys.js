// Exercise the offline design without starting a control plane.
import { checkIcons } from './icons.js'
import { chromium } from 'playwright-core'
import { mkdir } from 'node:fs/promises'
import { pathToFileURL } from 'node:url'
import assert from 'node:assert/strict'
await mkdir('.cache/journeys', { recursive: true })
const browser = await chromium.launch({ executablePath: process.env.CHROME })
try {
  for (const width of [1440, 390]) {
    const p = await browser.newPage({
      viewport: { width, height: width > 800 ? 960 : 844 },
    })
    p.setDefaultTimeout(2000)
    const errors = []
    p.on('pageerror', (e) => errors.push(e.message))
    await p.goto(pathToFileURL('web/design/dist/Journeys.html').href)
    const click = (t) =>
      p
        .getByRole('button', { name: t, exact: typeof t === 'string' })
        .first()
        .click()
    const shot = async (label) => {
      await p.waitForTimeout(120)
      await p.evaluate(() => document.fonts.ready)
      const marks = await p.evaluate(checkIcons)
      if (label === 'work' || label === 'found') assert(marks > 0)
      await p.screenshot({
        path: '.cache/journeys/' + width + '-' + label + '.png',
      })
      if (
        await p.evaluate(
          () => document.documentElement.scrollWidth > innerWidth,
        )
      )
        throw Error('overflow ' + label)
    }
    const menu = async () => {
      if (width < 800) await click('Conversations')
    }
    await shot('work')
    await p.locator('.composer textarea').fill('Keep my draft')
    await click('Terminal')
    await click('Chat')
    assert.equal(
      await p.locator('.composer textarea').inputValue(),
      'Keep my draft',
    )
    await click('Allow once')
    await click('Ask another agent')
    await shot('team')
    await click('Send for review')
    await click(/Review · Fix retry/)
    await click('Simulate completion')
    await click(/Back to Fix/)
    await p.getByText(/Review complete. No regressions/).waitFor()
    await shot('result')
    await menu()
    await click(/Review API changes/)
    await click('Reconnect Claude')
    await shot('auth')
    await click('Open provider demo')
    await click('Simulate failure')
    await shot('fail')
    await click('Retry sign-in')
    await click('Open provider demo')
    await click('Confirm sign-in')
    await menu()
    await click(/Machines/)
    await click(/Atlas Mac/)
    await shot('found')
    await click(/Investigate build/)
    await shot('terminal')
    await menu()
    await click(/Trace a slow build/)
    await p.locator('.composer textarea').fill('After reconnect')
    await click('Simulate reconnect')
    assert.equal(
      await p.locator('.composer textarea').inputValue(),
      'After reconnect',
    )

    await menu()
    await click('Try a flow')
    await click(/First visit/)
    await shot('start')
    await click('Simulate account creation')
    await click('Connect a machine')
    await shot('pair')
    await click('Simulate pairing request')
    await click('Connect Atlas')
    await click('Sign in')
    await click('Open provider demo')
    await click('Confirm sign-in')
    await click('Start chat')
    await shot('new')
    await click('Try a sample request')
    await click('Send')
    await shot('sent')
    assert.deepEqual(errors, [])
    await p.close()
  }
} finally {
  await browser.close()
}
