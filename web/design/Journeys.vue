<script setup>
import RunVitals from '../RunVitals.vue'
import ProviderAvatar from '../ProviderAvatar.vue'
import { ref, computed, nextTick, onMounted } from 'vue'
import WorkspaceIcon from '../WorkspaceIcon.vue'
import { hdIcon } from '@etesian-design/quasar'

const samples = [
  [
    'Fix retry logic',
    'Codex',
    'Atlas',
    'Harbour',
    'review',
    'The checkout test now reproduces the duplicate charge. I found a second retry in the HTTP client.',
  ],
  [
    'Review API changes',
    'Claude Code',
    'Orion',
    'Harbour',
    'auth',
    'I compared the two API versions. There is one change to the receipt response left to check.',
  ],
  [
    'Update changelog',
    'Hermes',
    'Lyra',
    'Harbour',
    'running',
    'I grouped the last six changes by the people they affect. I’m checking the release dates now.',
  ],
  [
    'Trace a slow build',
    'Codex',
    'Vega',
    'Beacon',
    'offline',
    'The compile step took 43 seconds longer than the last successful build.',
  ],
  [
    'Explain the parser',
    'Claude Code',
    'Atlas',
    'Beacon',
    'done',
    'The parser separates syntax from type checking. I saved the explanation in docs/parser.md.',
  ],
]
const equipment = [
  ['Atlas', 'Mac Studio', 'Codex', 'Claude Code'],
  ['Orion', 'MacBook Pro', 'Claude Code', 'Codex'],
  ['Lyra', 'Linux workstation', 'Hermes'],
  ['Vega', 'Raspberry Pi', 'Codex'],
]
const statuses = {
  review: 'Needs approval',
  auth: 'Sign in',
  running: 'Working',
  offline: 'Disconnected',
  done: 'Finished',
  stopped: 'Stopped',
  waiting: 'Waiting for you',
}
function job(
  title,
  tool,
  machine,
  folder,
  state,
  reply,
  prompt = title,
  account = 'Work',
) {
  return {
    title,
    tool,
    machine,
    folder,
    state,
    reply,
    prompt,
    account,
    cpu: { Atlas: 12.4, Orion: 4.2, Lyra: 33.8, Vega: 8.5 }[machine],
    memory: { Atlas: 312, Orion: 440, Lyra: 718, Vega: 185 }[machine],
    log: [],
    draft: '',
    mode: 'Chat',
    watch: 'Off',
    limit: 'None',
    decision: '',
    children: [],
  }
}
const resetDemo = () => location.reload()
const personal = ref([])
function addAccount() {
  personal.value.push(host.value + '|' + tool.value)
}
function hasAccount(a) {
  return a === 'Work' || personal.value.includes(host.value + '|' + tool.value)
}
function useAccount(a) {
  if (!hasAccount(a) || needsAuth(host.value, tool.value, a))
    return authenticate(
      host.value,
      tool.value,
      a,
      surface.value === 'new' ? 'switch' : 'new',
    )
  account.value = a
  if (surface.value === 'new') dismiss()
  else view('new')
}
const jobs = ref(samples.map((s) => job(...s)))
jobs.value[0].prompt =
  'Find out why checkout sometimes retries a successful payment. Add a test before changing the client.'
const current = ref(jobs.value[0]),
  surface = ref('work'),
  layer = ref(''),
  stack = ref([])
const machines = ref(equipment.slice()),
  device = ref('Atlas'),
  fresh = ref(false),
  offline = ref(true),
  expired = ref(true)
const deviceInfo = computed(() =>
  machines.value.find((m) => m[0] === device.value),
)
const blocked = (m) => m === 'Vega' && offline.value
const needsAuth = (m, t, a) =>
  (m === 'Orion' || (fresh.value && m === 'Atlas')) &&
  t === 'Claude Code' &&
  a === 'Work' &&
  expired.value
const filter = ref(''),
  question = ref(''),
  folder = ref('Harbour'),
  tool = ref('Codex'),
  host = ref('Atlas'),
  account = ref('Work')
const list = computed(() =>
  jobs.value.filter((j) =>
    [j.title, j.machine, j.folder, j.tool]
      .join(' ')
      .toLowerCase()
      .includes(filter.value.toLowerCase()),
  ),
)
const ready = computed(() =>
  machines.value.flatMap(([m, _, ...tools]) => tools.map((t) => ({ m, t }))),
)
const selected = ref(null),
  stream = ref(),
  route = ref(''),
  intent = ref(''),
  detail = ref(''),
  browser = ref(false)

const chat = computed(() => current.value?.mode === 'Chat')
const targets = computed(() =>
  ready.value.filter(
    (r) =>
      !blocked(r.m) &&
      r.m !== current.value?.machine &&
      !needsAuth(r.m, r.t, 'Work'),
  ),
)
onMounted(bottom)
function bottom() {
  nextTick(() => {
    if (stream.value) stream.value.scrollTop = stream.value.scrollHeight
  })
}
function pop(page) {
  if (layer.value) stack.value.push(layer.value)
  layer.value = page
}
function back() {
  layer.value = stack.value.pop() || ''
}
function dismiss() {
  layer.value = ''
  stack.value = []
  browser.value = false
}
function view(page) {
  dismiss()
  surface.value = page
  filter.value = ''
  bottom()
}
function open(j) {
  current.value = j
  view('work')
}
function compose() {
  if (current.value && !question.value) {
    const j = current.value
    host.value = j.machine
    tool.value = j.tool
    account.value = j.account
    folder.value = j.folder
  }
  view('new')
}
function choose(m, t) {
  host.value = m
  tool.value = t
  account.value = 'Work'
  back()
}
function submit() {
  if (!question.value.trim() || blocked(host.value)) return
  if (needsAuth(host.value, tool.value, account.value))
    return authenticate(host.value, tool.value, account.value, 'launch')
  const j = job(
    question.value.trim().slice(0, 52),
    tool.value,
    host.value,
    folder.value,
    'running',
    'I’m reading the files in ' + folder.value + ' before making changes.',
    question.value.trim(),
    account.value,
  )
  jobs.value.unshift(j)
  question.value = ''
  open(jobs.value[0])
}
function respond() {
  const j = current.value
  if (!j.draft.trim()) return
  j.log.push(
    [j.mode === 'Terminal' ? 'Input' : 'You', j.draft],
    [j.tool, 'I’ll check that next.'],
  )
  j.draft = ''
  j.state = 'running'
  bottom()
}
function decide(ok) {
  const j = current.value
  j.decision = ok ? 'Allowed once' : 'Declined'
  j.state = ok ? 'running' : 'waiting'
  j.log.push(
    ['You', j.decision + ' · npm test -- checkout'],
    [
      j.tool,
      ok
        ? '28 tests passed, including the duplicate charge case. I’m checking the final diff.'
        : 'I skipped the test run. How would you like to proceed?',
    ],
  )
  bottom()
}
function inspect(m) {
  device.value = m
  view('machine')
}
function pair() {
  pop('pair')
}
function paired() {
  device.value = 'Atlas'
  if (!machines.value.some((m) => m[0] === device.value))
    machines.value.push(equipment.find((m) => m[0] === device.value))

  inspect(device.value)
}
function authenticate(m, t, a, why) {
  selected.value = { m, t, a }
  intent.value = why
  browser.value = false
  pop('auth')
}
function signed() {
  const { m, t, a } = selected.value
  if (needsAuth(m, t, a)) expired.value = false
  if (a === 'Personal') addAccount()
  jobs.value
    .filter(
      (j) =>
        j.state === 'auth' &&
        j.machine === m &&
        j.tool === t &&
        j.account === a,
    )
    .forEach((j) => {
      j.state = 'running'
      j.log.push([t, 'Connected again. Continuing from the receipt response.'])
    })
  if (intent.value === 'launch') {
    dismiss()
    submit()
  } else if (intent.value === 'new') {
    dismiss()
    host.value = m
    tool.value = t
    account.value = a
    surface.value = 'new'
  } else if (intent.value === 'switch') {
    account.value = a
    dismiss()
  } else {
    dismiss()
    bottom()
  }
}
function reconnect() {
  offline.value = false
  jobs.value
    .filter((j) => j.machine === 'Vega' && j.state === 'offline')
    .forEach((j) => (j.state = 'running'))
  dismiss()
}
function local(live) {
  const existing = jobs.value.find((j) => j.local === live)
  if (existing) return open(existing)
  const j = job(
    live ? 'Investigate build cache' : 'Refactor receipt totals',
    'Codex',
    'Atlas',
    'Harbour',
    'running',
    live
      ? 'Reading the build log on Atlas. The cache lookup is missing the compiler version.'
      : 'I restored the conversation. The rounding tests were the last step.',
  )
  j.local = live
  j.mode = live ? 'Terminal' : 'Chat'
  j.account = 'Personal'
  jobs.value.unshift(j)
  open(jobs.value[0])
}
function team(kind) {
  route.value = kind
  selected.value = targets.value[0]
  detail.value =
    kind === 'watch'
      ? 'Summarize the failure and tell me what to try next.'
      : 'Check the changes for regressions. Report your findings without editing files.'
  pop('team')
}
function dispatch() {
  const j = current.value,
    { m, t } = selected.value
  if (route.value === 'watch')
    j.watch = t + ' on ' + m + ' will investigate a failure'
  else {
    const child = job(
      'Review · ' + j.title,
      t,
      m,
      j.folder,
      'running',
      'I’m checking the supplied patch in a separate workspace.',
      detail.value,
    )
    child.parent = j
    j.children.push(child)
    jobs.value.unshift(child)
  }
  dismiss()
  bottom()
}
function finish() {
  const j = current.value
  j.state = 'done'
  j.log.push([
    j.tool,
    j.parent
      ? 'No regressions found. All 28 checkout tests pass.'
      : 'Finished. The final checks passed.',
  ])
  if (j.parent)
    j.parent.log.push([
      j.tool + ' on ' + j.machine,
      'Review complete. No regressions found. All 28 tests pass.',
    ])
  dismiss()
  bottom()
}
function first() {
  jobs.value = []
  machines.value = []
  current.value = null
  fresh.value = true
  question.value = ''
  folder.value = 'Harbour'
  host.value = 'Atlas'
  account.value = 'Work'
  personal.value = []
  expired.value = true
  view('start')
}
function scenario(i) {
  const j = jobs.value.find((j) => j.state === i)
  if (j) open(j)
}
</script>
<template>
  <div class="journey" :class="{ listing: surface === 'list' }">
    <aside>
      <div class="wordmark">
        <svg width="36" height="36" viewBox="0 0 40 40">
          <path
            d="M9 12 20 6 31 12 31 26 20 33 9 26 9 12 31 26M31 12 9 26"
            stroke="#70cbff"
            stroke-width="2"
            fill="none"
          />
          <circle
            v-for="[x, y] in [
              [9, 12],
              [20, 6],
              [31, 12],
              [31, 26],
              [20, 33],
              [9, 26],
            ]"
            :cx="x"
            :cy="y"
            r="4"
            fill="white"
          />
        </svg>
        Synaxis
      </div>
      <template v-if="machines.length">
        <q-btn
          no-caps
          color="primary"
          :icon="hdIcon('add')"
          label="New conversation"
          @click="compose"
        />
        <button class="rowlink" @click="view('machines')">
          <WorkspaceIcon art="monitor" color="#1984a5" :size="32" />Machines
          <small>{{ machines.length }}</small>
        </button>
        <input
          class="find"
          v-model="filter"
          placeholder="Search conversations"
          aria-label="Search conversations"
        />
        <div class="recents">
          <template v-for="section in ['Needs you', 'Recent']">
            <template
              v-if="
                list.some(
                  (j) =>
                    ['auth', 'review'].includes(j.state) ===
                    (section === 'Needs you'),
                )
              "
            >
              <label>{{ section }}</label>
              <button
                class="thread"
                v-for="j in list.filter(
                  (j) =>
                    ['auth', 'review'].includes(j.state) ===
                    (section === 'Needs you'),
                )"
                :class="{ chosen: current === j && surface === 'work' }"
                @click="open(j)"
              >
                <ProviderAvatar :tool="j.tool" :size="30" /><span
                  ><b>{{ j.title }}</b
                  ><small
                    >{{ j.machine }} · {{ statuses[j.state] }}</small
                  ></span
                >
              </button>
            </template></template
          >
          <p v-if="filter && !list.length">No matches. Try the machine name.</p>
        </div></template
      >
      <div class="foot">
        <button @click="pop('guide')">
          Try a flow <q-icon :name="hdIcon('chevron-right')" /></button
        ><span>Design preview · Sample data</span>
      </div>
    </aside>
    <main>
      <header>
        <button
          class="mobile"
          v-if="machines.length"
          @click="view('list')"
          aria-label="Conversations"
        >
          <q-icon :name="hdIcon('menu')" />
        </button>
        <template v-if="surface === 'work'">
          <div class="shrink">
            <b>{{ current.title }}</b
            ><small
              >{{ current.folder }} · {{ current.tool }} on
              {{ current.machine }} · {{ current.account }}</small
            >
          </div>
          <div class="run-status">
            <span>{{ statuses[current.state] }}</span>
            <RunVitals
              :cpu="current.cpu"
              :memory="current.memory"
              :last="['offline', 'done', 'stopped'].includes(current.state)"
              :terminal-only="current.local === true"
            />
          </div>
          <div class="seg">
            <button
              v-for="mode in ['Chat', 'Terminal']"
              :aria-pressed="current.mode === mode"
              @click="
                () => {
                  current.mode = mode
                  bottom()
                }
              "
            >
              {{ mode }}
            </button>
          </div>
          <button
            class="more"
            aria-label="Conversation options"
            @click="pop('options')"
          >
            •••
          </button>
        </template>
        <template v-else
          ><strong>{{
            {
              machines: 'Machines',
              machine: device,
              new: 'New conversation',
              start: 'Welcome',
            }[surface]
          }}</strong
          ><button v-if="surface === 'machine'" @click="view('machines')">
            All machines</button
          ><button v-else @click="pop('guide')">Try a flow</button></template
        >
      </header>
      <template v-if="surface === 'work'">
        <div ref="stream" class="scroll" :class="{ terminal: !chat }">
          <div class="reading">
            <button v-if="current.parent" @click="open(current.parent)">
              ← Back to {{ current.parent.title }}
            </button>
            <div v-if="chat" class="mine">{{ current.prompt }}</div>
            <pre v-else
              >{{ current.machine }} ~/{{ current.folder }} $ {{ current.tool }}
› {{ current.prompt }}</pre
            >
            <div class="by">
              <ProviderAvatar :tool="current.tool" /><b>{{ current.tool }}</b>
            </div>
            <p>{{ current.reply }}</p>
            <template v-if="current.title === 'Fix retry logic'">
              <details open>
                <summary>src/http/retry.ts · 2 lines changed</summary>
                <pre class="diff"><del>− if (attempt &lt; 3) retry()</del>
<ins>+ if (!accepted &amp;&amp; attempt &lt; 3) retry()</ins></pre>
              </details>
              <div v-if="current.state === 'review'" class="notice">
                <h2>Allow Codex to run this test?</h2>
                <code>npm test -- checkout</code>
                <p>
                  Runs once inside Harbour on Atlas. This does not grant access
                  to other commands.
                </p>
                <div class="actions">
                  <q-btn
                    color="primary"
                    no-caps
                    label="Allow once"
                    @click="decide(true)"
                  /><button @click="decide(false)">Decline</button>
                </div>
              </div>
            </template>
            <div
              v-for="[author, text] in current.log"
              :class="author === 'You' ? 'mine' : 'update'"
            >
              <b v-if="author !== 'You'">{{ author }}</b>
              <p>{{ text }}</p>
            </div>
            <div v-if="current.state === 'auth'" class="notice">
              <h2>Claude needs you to sign in again</h2>
              <p>
                Your conversation and draft are saved. Reconnect Work on Orion
                to continue.
              </p>
              <q-btn
                no-caps
                color="primary"
                label="Reconnect Claude"
                @click="
                  () => {
                    authenticate(
                      current.machine,
                      current.tool,
                      current.account,
                      'continue',
                    )
                  }
                "
              />
            </div>
            <div v-if="current.state === 'offline'" class="notice">
              <h2>Vega lost its connection</h2>
              <p>
                You’re seeing its last message. Keep writing here. Nothing will
                be sent automatically.
              </p>
              <button @click="reconnect">Simulate reconnect</button>
            </div>
            <button
              v-for="child in current.children"
              class="choice"
              @click="open(child)"
            >
              <ProviderAvatar :tool="child.tool" /><span
                ><b>{{ child.title }}</b
                ><small
                  >{{ child.tool }} on {{ child.machine }} ·
                  {{ statuses[child.state] }}</small
                ></span
              >→
            </button>
            <div v-if="current.state === 'running'" class="progressline">
              <span></span>Working on {{ current.machine }}
              <button @click="finish">Simulate completion</button>
            </div>
          </div>
        </div>
        <div class="dock">
          <div class="shortcuts">
            <button v-if="targets.length" @click="team('review')">
              Ask another agent</button
            ><button @click="pop('watch')">
              {{
                current.watch === 'Off' ? 'Notify me' : current.watch
              }}</button
            ><button @click="pop('options')">Details</button>
          </div>
          <form
            class="composer"
            @submit.prevent="respond"
            v-if="!['done', 'stopped'].includes(current.state)"
          >
            <textarea
              rows="2"
              v-model="current.draft"
              :placeholder="
                chat ? 'Message ' + current.tool + '…' : 'Terminal input…'
              "
              @keydown.enter.exact.prevent="
                !['review', 'auth', 'offline'].includes(current.state) &&
                respond()
              "
            />
            <q-btn
              type="submit"
              no-caps
              color="primary"
              label="Send"
              :disable="
                !current.draft.trim() ||
                ['review', 'auth', 'offline'].includes(current.state)
              "
            />
          </form>
          <button
            v-else-if="['done', 'stopped'].includes(current.state)"
            @click="current.state = 'waiting'"
          >
            Continue conversation
          </button>
        </div>
      </template>
      <div v-else class="scroll">
        <div class="reading">
          <template v-if="surface === 'start'">
            <label>First visit</label>
            <h1>Make this workspace yours</h1>
            <p>
              Create your owner account. Then connect the computer where your
              agents run.
            </p>
            <p class="hint">
              Preview only. No password or account is collected.
            </p>
            <q-btn
              color="primary"
              no-caps
              label="Simulate account creation"
              @click="view('machines')"
            />
          </template>
          <template v-if="surface === 'new'">
            <label>New conversation</label>
            <h1>What should we work on?</h1>
            <form class="startbox" @submit.prevent="submit">
              <textarea
                rows="4"
                autofocus
                v-model="question"
                placeholder="Describe the work…"
                aria-label="Describe the work"
              />
              <div class="actions">
                <button type="button" @click="pop('agents')">
                  <ProviderAvatar :tool="tool" :size="28" />{{ tool }} on
                  {{ host }}</button
                ><button type="button" @click="pop('accounts')">
                  {{ account }}</button
                ><button type="button" @click="pop('folders')">
                  {{ folder }}
                </button>
                <q-btn
                  no-caps
                  type="submit"
                  :disable="!question.trim() || blocked(host)"
                  color="primary"
                  :label="
                    needsAuth(host, tool, account) ? 'Sign in and send' : 'Send'
                  "
                />
              </div>
            </form>
            <p v-if="blocked(host)">
              This machine is offline.
              <button @click="pop('agents')">Choose another</button>
            </p>
            <p v-else class="hint">
              Using {{ account }} in ~/{{ folder }} on {{ host }}. Select any of
              these to change it.
            </p>
            <button
              v-if="!question"
              @click="
                question =
                  'Check why the checkout test is failing. Show me your findings.'
              "
            >
              Try a sample request
            </button>
          </template>
          <template v-if="surface === 'machines'">
            <h1>
              {{
                machines.length ? 'Your machines' : 'Where do your agents run?'
              }}
            </h1>
            <p v-if="!machines.length">
              Connect one machine to discover the agents and conversations
              already there.
            </p>
            <button
              class="choice"
              v-for="[m, os, ...tools] in machines"
              @click="inspect(m)"
            >
              <WorkspaceIcon art="monitor" color="#1984a5" :size="42" /><span
                ><b>{{ m }}</b
                ><small>{{ os }} · {{ tools.join(' · ') }}</small></span
              ><span>{{ blocked(m) ? 'Offline' : 'Connected' }}</span>
            </button>
            <q-btn
              no-caps
              color="primary"
              v-if="!machines.length"
              label="Connect a machine"
              @click="pair"
            />
          </template>
          <template v-if="surface === 'machine'">
            <label>{{ deviceInfo[1] }}</label>
            <h1>{{ device }}</h1>
            <template v-if="blocked(device)"
              ><p>Connection lost. Your conversations are saved.</p>
              <button @click="reconnect">Simulate reconnect</button></template
            >
            <template v-else>
              <h2>Available agents</h2>
              <div v-for="t in deviceInfo.slice(2)" class="choice">
                <ProviderAvatar :tool="t" /><span
                  ><b>{{ t }}</b
                  ><small
                    >Work ·
                    {{
                      needsAuth(device, t, 'Work') ? 'Sign-in expired' : 'Ready'
                    }}</small
                  ></span
                >
                <button
                  v-if="needsAuth(device, t, 'Work')"
                  @click="authenticate(device, t, 'Work', 'machine')"
                >
                  Sign in</button
                ><button
                  v-else
                  @click="
                    () => {
                      host = device
                      tool = t
                      account = 'Work'
                      view('new')
                    }
                  "
                >
                  Start chat
                </button>
                <button
                  @click="
                    () => {
                      host = device
                      tool = t
                      pop('accounts')
                    }
                  "
                >
                  Accounts
                </button>
              </div>
              <template v-if="device === 'Atlas'"
                ><h2>Found on Atlas</h2>
                <p>Codex · Personal · Shared by the machine owner</p>
                <button class="choice" @click="local(true)">
                  <ProviderAvatar tool="Codex" /><span
                    ><b>Investigate build cache</b
                    ><small>Harbour · Working</small></span
                  >Open
                </button>
                <button class="choice" @click="local(false)">
                  <ProviderAvatar tool="Codex" /><span
                    ><b>Refactor receipt totals</b
                    ><small>Harbour · Idle</small></span
                  >Resume
                </button>
              </template>
              <details>
                <summary>Machine tools</summary>
                <p>CPU 18% · Memory 9 of 32 GB</p>
                <button @click="pop('shell')">Open machine terminal</button>
              </details>
            </template>
          </template>
        </div>
      </div>
    </main>
    <div
      class="shade"
      v-if="layer"
      @click.self="dismiss"
      @keydown.esc="dismiss"
    >
      <section class="sheet" role="dialog" aria-modal="true">
        <div class="actions top">
          <button v-if="stack.length" @click="back">← Back</button
          ><label v-else>Synaxis</label><button @click="dismiss">Close</button>
        </div>
        <template v-if="layer === 'guide'">
          <h1>Try a flow</h1>
          <p>
            No accounts, commands or network connections are used. Reload to
            restore the examples.
          </p>
          <button class="choice" @click="first">
            First visit · connect a Mac and send a request →
          </button>
          <button
            class="choice"
            v-if="machines.some((m) => m[0] === 'Atlas')"
            @click="inspect('Atlas')"
          >
            Find a conversation already open on Atlas →
          </button>
          <button
            class="choice"
            v-if="expired && !fresh"
            @click="scenario('auth')"
          >
            Reconnect Claude without leaving the conversation →
          </button>
          <button
            class="choice"
            v-if="!fresh"
            @click="open(jobs.find((j) => j.title === 'Fix retry logic'))"
          >
            Review a command and ask a second agent to check the patch →
          </button>
          <button
            class="choice"
            v-if="offline && !fresh"
            @click="scenario('offline')"
          >
            Keep a draft while a machine is offline →
          </button>
          <button @click="resetDemo">Reset examples</button>
        </template>
        <template v-if="layer === 'pair'">
          <h1>Connect your computer</h1>
          <p>
            Install the Synaxis client on the computer that runs your agents.
            Open it and enter this temporary pairing code.
          </p>
          <div class="paircode">684 129</div>
          <p class="hint">Example only · expires in five minutes</p>
          <q-btn
            no-caps
            color="primary"
            label="Simulate pairing request"
            @click="pop('verify')"
          />
        </template>
        <template v-if="layer === 'verify'">
          <h1>Is this your computer?</h1>
          <div class="choice">
            <WorkspaceIcon art="monitor" color="#1787b8" :size="46" /><b
              >Atlas · macOS</b
            >
          </div>
          <p>
            Check that both screens show <b>blue harbour</b>. Connecting lets
            you run agents here. Machine shell access stays off.
          </p>
          <q-btn
            no-caps
            color="primary"
            label="Connect Atlas"
            @click="paired"
          />
          <button @click="dismiss">Reject</button>
        </template>
        <template v-if="layer === 'agents'">
          <h1>Where should this run?</h1>
          <button
            class="choice"
            v-for="{ m, t } in ready"
            :disabled="blocked(m)"
            @click="choose(m, t)"
          >
            <ProviderAvatar :tool="t" /><span
              ><b>{{ t }}</b
              ><small
                >{{ m }} ·
                {{
                  blocked(m)
                    ? 'Offline'
                    : needsAuth(m, t, 'Work')
                      ? 'Sign in required'
                      : 'Available'
                }}</small
              ></span
            >
          </button>
        </template>
        <template v-if="layer === 'folders'">
          <h1>Choose a folder on {{ host }}</h1>
          <button
            v-for="f in ['Harbour', 'Beacon', 'Notes']"
            class="choice"
            @click="
              () => {
                folder = f
                back()
              }
            "
          >
            ~/{{ f }}
          </button>
        </template>
        <template v-if="layer === 'accounts'">
          <h1>{{ tool }} on {{ host }}</h1>
          <p>
            Keep work and personal sign-ins separate. Each uses its own profile
            on {{ host }}.
          </p>
          <button
            class="choice"
            v-for="a in ['Work', 'Personal']"
            @click="useAccount(a)"
          >
            <ProviderAvatar :tool="tool" /><span
              ><b>{{ a }}</b
              ><small>{{
                needsAuth(host, tool, a)
                  ? 'Expired'
                  : hasAccount(a)
                    ? 'Ready'
                    : 'Sign in to add this account'
              }}</small></span
            >
          </button>
          <button @click="pop('link')">
            Use a profile already on this machine
          </button>
        </template>
        <template v-if="layer === 'link'">
          <h1>Share an existing profile</h1>
          <p>
            The machine owner chooses which folders to share. This grants access
            to the signed-in account.
          </p>
          <q-btn
            color="primary"
            no-caps
            label="Simulate sharing Personal"
            @click="
              () => {
                addAccount()
                account = 'Personal'
                dismiss()
              }
            "
          />
        </template>
        <template v-if="layer === 'auth'">
          <h1>
            {{ browser ? 'Confirm the account' : 'Sign in to ' + selected.t }}
          </h1>
          <p>
            {{ selected.a }} on {{ selected.m }} ·
            {{
              intent === 'continue'
                ? 'Your conversation stays open.'
                : 'The provider saves the login on that machine.'
            }}
          </p>
          <template v-if="!browser"
            ><p>
              Open the provider in your browser. Synaxis will check the
              connection when you return.
            </p>
            <q-btn
              no-caps
              color="primary"
              label="Open provider demo"
              @click="browser = true"
          /></template>
          <template v-else
            ><p>
              This simulates a completed provider challenge. No password or code
              is collected.
            </p>
            <q-btn
              no-caps
              color="primary"
              label="Confirm sign-in"
              @click="signed"
            />
            <button @click="pop('failed')">Simulate failure</button></template
          >
        </template>
        <template v-if="layer === 'failed'">
          <h1>Sign-in wasn’t saved</h1>
          <p>
            {{ selected.t }} could not save credentials on {{ selected.m }}.
            Your draft is safe. Check the machine’s credential store before
            trying again.
          </p>
          <button
            @click="
              () => {
                browser = false
                back()
              }
            "
          >
            Retry sign-in
          </button>
        </template>
        <template v-if="layer === 'options'">
          <h1>{{ current.title }}</h1>
          <p>
            {{ current.tool }} · {{ current.account }} · {{ current.machine }} /
            {{ current.folder }}
          </p>
          <RunVitals
            :cpu="current.cpu"
            :memory="current.memory"
            :last="['offline', 'done', 'stopped'].includes(current.state)"
            :terminal-only="current.local === true"
          />
          <button class="choice" @click="pop('limit')">
            Resource limits <small>{{ current.limit }}</small>
          </button>
          <button class="choice" @click="pop('watch')">
            When work stops <small>{{ current.watch }}</small>
          </button>
          <button
            class="choice"
            @click="
              () => {
                authenticate(
                  current.machine,
                  current.tool,
                  current.account,
                  'continue',
                )
              }
            "
          >
            Sign in again
          </button>
          <button class="choice" @click="inspect(current.machine)">
            Inspect {{ current.machine }}
          </button>
          <button
            v-if="current.state === 'running'"
            class="danger"
            @click="pop('stop')"
          >
            Stop this run
          </button>
        </template>
        <template v-if="layer === 'limit'"
          ><h1>Limit this run</h1>
          <p>
            Applies to this agent only. If its memory exceeds the safety limit
            the client may stop the run.
          </p>
          <button
            class="choice"
            v-for="value in ['1 CPU · 2 GiB', '2 CPUs · 4 GiB', 'None']"
            @click="
              () => {
                current.limit = value
                back()
              }
            "
          >
            {{ value }}
          </button>
        </template>
        <template v-if="layer === 'stop'"
          ><h1>Stop {{ current.tool }}?</h1>
          <p>
            The agent will stop working on {{ current.machine }}. Edits already
            made will remain.
          </p>
          <button
            class="danger"
            @click="
              () => {
                current.state = 'stopped'
                dismiss()
              }
            "
          >
            Stop run
          </button>
          <button @click="back">Keep working</button></template
        >
        <template v-if="layer === 'watch'"
          ><h1>When work stops</h1>
          <button
            class="choice"
            v-for="value in [
              'Notify on failure',
              'Notify when finished',
              'Off',
            ]"
            @click="
              () => {
                current.watch = value
                dismiss()
              }
            "
          >
            {{ value }}
          </button>
          <button v-if="targets.length" class="choice" @click="team('watch')">
            Ask another agent to investigate a failure
          </button>
        </template>
        <template v-if="layer === 'team'">
          <h1>
            {{
              route === 'watch'
                ? 'Who should investigate?'
                : 'Who should review the patch?'
            }}
          </h1>
          <button
            class="choice"
            v-for="r in targets"
            :aria-pressed="r.m === selected.m && r.t === selected.t"
            @click="selected = r"
          >
            <ProviderAvatar :tool="r.t" /><span
              ><b>{{ r.t }} on {{ r.m }}</b
              ><small>Work · {{ current.folder }}</small></span
            >
          </button>
          <textarea
            rows="3"
            class="brief"
            aria-label="Instructions"
            v-model="detail"
          />
          <p>
            {{
              route === 'watch'
                ? 'Shares the failure summary only if this run fails.'
                : 'Shares the patch and these instructions in a separate checkout. You review the result here.'
            }}
          </p>
          <q-btn
            color="primary"
            no-caps
            :disable="!detail.trim()"
            :label="route === 'watch' ? 'Save response' : 'Send for review'"
            @click="dispatch"
          />
        </template>
        <template v-if="layer === 'shell'"
          ><h1>Machine terminal</h1>
          <p>
            Shell access is disabled on {{ device }}. The machine owner can
            enable it in the client. Agent conversations still work.
          </p>
          <button @click="back">Return to machine</button></template
        >
      </section>
    </div>
  </div>
</template>
