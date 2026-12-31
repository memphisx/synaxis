<script setup>
import ProviderAvatar from '../ProviderAvatar.vue'
import { HdAvatar } from '@etesian-design/vue'
import { ref, computed, watch } from 'vue'
import { hdIcon } from '@etesian-design/quasar'
import WorkspaceIcon from '../WorkspaceIcon.vue'
import { Notify } from 'quasar'
import { h } from 'vue'
const reset = () => {
  location.hash = 'overview'
  location.reload()
}
const nav = [
  ['overview', 'Overview', 'grid', 'tiles', '#1589da'],
  ['clients', 'Clients', 'window', 'monitor', '#1789ba'],
  ['session', 'Sessions', 'list', 'terminal', '#627988'],
  ['inbox', 'Inbox', 'mail', 'mail', '#e57921'],
  ['tasks', 'Delegations', 'share', 'sharing', '#009e9f'],
  ['factory', 'Factory', 'split', 'package', '#7358d3'],
  ['history', 'History', 'clock', 'clock', '#5583be'],
  ['profiles', 'Profiles', 'lock', 'security', '#4981bb'],
  ['flows', 'User flows', 'info', 'maps', '#618a3b'],
]
const titles = {
  profiles: 'Profiles',
  overview: 'Overview',
  clients: 'Clients',
  session: 'Session',
  inbox: 'Inbox',
  tasks: 'Delegations',
  factory: 'Software factory',
  history: 'Session history',
  flows: 'User flows',
  launch: 'New session',
  supervision: 'Supervision',
}
const machines = [
  {
    name: 'Atlas',
    os: 'macOS · M3 Pro',
    ip: '192.168.1.28',
    tools: ['Codex', 'Claude Code'],
    cpu: 32,
    mem: 14,
    art: 'monitor',
    color: '#238cda',
    repo: '~/Git/harbour',
  },
  {
    name: 'Orion',
    os: 'Linux · x86_64',
    ip: '192.168.1.42',
    tools: ['Claude Code', 'Hermes'],
    cpu: 61,
    mem: 21,
    art: 'terminal',
    color: '#60717f',
    repo: '/work/harbour',
  },
  {
    name: 'Lyra',
    os: 'Linux · ARM64',
    ip: '192.168.1.65',
    tools: ['Hermes', 'Codex'],
    cpu: 12,
    mem: 5,
    art: 'vm',
    color: '#00a294',
    repo: '/home/dev/harbour',
  },
  {
    name: 'Vega',
    os: 'macOS · M2',
    ip: '192.168.1.72',
    tools: ['Codex'],
    cpu: 0,
    mem: 0,
    art: 'monitor',
    color: '#828b92',
    repo: '~/Git/harbour',
  },
]
const person = ref(1),
  profiles = ref([
    { label: 'work', host: 0, tool: 'Codex', signed: true },
    { label: 'release', host: 1, tool: 'Claude Code', signed: false },
    { label: 'ci', host: 2, tool: 'Hermes', signed: true },
    { label: 'docs', host: 0, tool: 'Codex', signed: true },
  ])
const identity = computed(() => profiles.value[person.value])
const sessions = ref([
  {
    title: 'Fix retry logic',
    tool: 'Codex',
    host: 0,
    status: 'Running',
    time: '18m 24s',
    cpu: 24,
    mem: '1.8',
    profile: 'work',
  },
  {
    title: 'Review API changes',
    tool: 'Claude Code',
    host: 1,
    status: 'Needs input',
    time: '12m 08s',
    cpu: 3,
    mem: '0.9',
    profile: 'review',
  },
  {
    title: 'Run integration tests',
    tool: 'Hermes',
    host: 2,
    status: 'Running',
    time: '08m 13s',
    cpu: 12,
    mem: '1.2',
    profile: 'ci',
  },
  {
    title: 'Update changelog',
    tool: 'Codex',
    host: 0,
    status: 'Quiet',
    time: '06m 37s',
    cpu: 1,
    mem: '0.6',
    profile: 'docs',
  },
  {
    title: 'Check release notes',
    tool: 'Hermes',
    host: 1,
    status: 'Running',
    time: '03m 12s',
    cpu: 14,
    mem: '0.7',
    profile: 'review',
  },
])
const evidence = {
  title: 'Previous test run',
  host: 2,
  tool: 'Hermes',
  profile: 'ci',
  status: 'Completed',
  time: '05m 11s',
  cpu: 0,
  mem: 0,
}
const initial = location.hash.slice(1)
const page = ref(Object.hasOwn(titles, initial) ? initial : 'overview'),
  menu = ref(false)
const focus = ref(0),
  host = ref(0),
  tool = ref('Codex'),
  profile = ref('work'),
  title = ref('Fix retry logic'),
  cpu = ref('100'),
  mem = ref('4096'),
  push = ref(true),
  quiet = ref('300'),
  interval = ref('600'),
  supervisor = ref('Orion'),
  reviewer = ref('Claude Code'),
  notes = ref(
    'Check the failing retry test and suggest the smallest safe fix.',
  ),
  failOnly = ref(true)
const reply = ref(
    'Use the existing API contract. Keep the response format unchanged.',
  ),
  answered = ref(false),
  approval = ref('pending'),
  finished = ref(false),
  monitored = ref(false),
  confirmStop = ref(false),
  selected = ref(3),
  chat = ref(false),
  search = ref(''),
  run = ref(false),
  summary = ref(
    'All 28 checks passed. The retry delay is now capped at 30 seconds.',
  )
const job = computed(() =>
  focus.value < 0 ? evidence : sessions.value[focus.value],
)
const input = computed({
  get: () => job.value.draft ?? '',
  set: (value) => {
    job.value.draft = value
  },
})
const count = computed(
  () => +!answered.value + +(approval.value === 'pending') + +!finished.value,
)
const active = computed(() =>
  sessions.value.filter((s) => s.status !== 'Stopped'),
)
const archived = [
  [
    'Repair cache invalidation',
    'Codex',
    'Atlas',
    'Completed',
    '09:12',
    '14m 20s',
  ],
  [
    'Check migration plan',
    'Claude Code',
    'Orion',
    'Failed',
    '08:54',
    '06m 09s',
  ],
  [
    'Benchmark queue workers',
    'Hermes',
    'Lyra',
    'Completed',
    '08:33',
    '21m 16s',
  ],
  [
    'Review authentication changes',
    'Claude Code',
    'Orion',
    'Completed',
    'Yesterday',
    '09m 56s',
  ],
  [
    'Investigate flaky tests',
    'Codex',
    'Atlas',
    'Interrupted',
    'Yesterday',
    '31m 12s',
  ],
  [
    'Update package docs',
    'Hermes',
    'Lyra',
    'Completed',
    'Yesterday',
    '05m 33s',
  ],
]
const flows = [
  [
    'Prepare a profile',
    'Check which machine holds the profile before signing in.',
    ['Clients', 'Profiles', 'Sign in', 'New session'],
    ['clients', 'profiles', 'profiles', 'launch'],
  ],
  [
    'Start a session',
    'Choose the machine, credentials and safeguards.',
    ['Clients', 'New session', 'Live terminal', 'Supervise'],
    ['clients', 'launch', 'session', 'supervision'],
  ],
  [
    'Answer an agent',
    'The requesting client retrieves your decision.',
    ['Inbox', 'Read question', 'Send reply', 'Resume work'],
    ['inbox', 'inbox', 'inbox', 'session'],
  ],
  [
    'Delegate work',
    'The operator approves the handoff and the result.',
    ['Proposal', 'Approval', 'Remote run', 'Publish result'],
    ['tasks', 'tasks', 'session', 'tasks'],
  ],
  [
    'Investigate a quiet session',
    'One review runs on another machine if the watch triggers.',
    ['Quiet alert', 'Inspect session', 'Supervisor', 'Follow-up'],
    ['overview', 'session', 'supervision', 'tasks'],
  ],
  [
    'Run a workflow',
    'Proposed. Pause at a review gate before the next stage.',
    ['Factory', 'Run checks', 'Review gate', 'Summary'],
    ['factory', 'session', 'factory', 'history'],
  ],
]
const steps = [
  ['01', 'Plan', 'Claude Code', 'Orion', 'Done'],
  ['02', 'Implement', 'Codex', 'Atlas', 'Done'],
  ['03', 'Test', 'Hermes', 'Lyra', 'Done'],
  ['04', 'Review', 'Operator', 'You', 'Needs input'],
  ['05', 'Summarise', 'Claude Code', 'Orion', 'Waiting'],
]
watch(supervisor, (v) => {
  reviewer.value = machines.find((m) => m.name === v).tools[0]
})
function go(p) {
  if (p === 'supervision' && supervisor.value === machines[job.value.host].name)
    supervisor.value = job.value.host === 0 ? 'Orion' : 'Atlas'
  if (p === 'launch' && host.value === 3) pick(0)
  page.value = p
  location.hash = p
  menu.value = false
  confirmStop.value = false
  window.scrollTo(0, 0)
}
window.addEventListener('hashchange', () => {
  const p = location.hash.slice(1)
  if (Object.hasOwn(titles, p)) page.value = p
})
function show(s) {
  focus.value = sessions.value.indexOf(s)
  go('session')
}
function pick(i) {
  host.value = i
  tool.value = machines[i].tools[0]
  profile.value = i === 0 ? 'work' : i === 1 ? 'review' : 'ci'
}
function start() {
  sessions.value.unshift({
    title: title.value || 'New session',
    tool: tool.value,
    host: host.value,
    status: 'Running',
    profile: profile.value,
    cpu: 4,
    time: '00m 01s',
    mem: '0.2',
  })
  show(sessions.value[0])
  notice('Session started in preview')
}
function notice(message) {
  Notify.create({ message, timeout: 1800 })
}
function tone(status) {
  return ['Needs input', 'Quiet', 'Review', 'Pending'].includes(status)
    ? 'amber'
    : ['Running', 'Completed', 'Done', 'Online'].includes(status)
      ? 'green'
      : status === 'Failed'
        ? 'red'
        : 'muted'
}
function send() {
  if (
    !['Stopped', 'Completed'].includes(job.value.status) &&
    input.value.trim()
  ) {
    ;(job.value.messages ??= []).push(input.value)
    input.value = ''
  }
}
function answer() {
  answered.value = true
  sessions.value.find((s) => s.title === 'Review API changes').status =
    'Running'
  notice('Reply sent to Orion')
}
const inboxItems = computed(() => [
  ...(!answered.value
    ? [['Question', 'Review API changes', 'Orion · Claude Code', '2m', 'inbox']]
    : []),
  ...(approval.value === 'pending'
    ? [['Approval', 'Test the retry patch', 'Atlas → Lyra', '5m', 'tasks']]
    : []),
  ...(!finished.value
    ? [['Review', 'Publish test summary', 'Lyra · Hermes', '9m', 'tasks']]
    : []),
])
const Spark = ({ seed = 1 }) =>
  h(
    'svg',
    { viewBox: '0 0 130 35', class: 'spark', preserveAspectRatio: 'none' },
    [
      h('polyline', {
        points: Array.from({ length: 32 }, (_, i) =>
          [
            i * 4.2,
            22 +
              5 * Math.sin(i * seed * 0.52) +
              3 * Math.cos(i * 1.61) -
              ((i + seed * 3) % 13 === 0 ? 13 : 0) -
              i * 0.14,
          ].join(','),
        ).join(' '),
        fill: 'none',
        stroke: 'currentColor',
        'stroke-width': 2,
        'stroke-linejoin': 'round',
      }),
    ],
  )
</script>
<template>
  <div class="shell">
    <div class="shade" v-if="menu" @click="menu = false"></div>
    <aside :class="{ open: menu }">
      <div class="logo">
        <svg width="38" height="38" viewBox="0 0 40 40">
          <path
            d="M9 12 20 6 31 12 31 26 20 33 9 26 9 12 31 26M31 12 9 26"
            stroke="#70cbff"
            stroke-width="2"
            fill="none"
          />
          <circle
            v-for="pt in [
              [9, 12],
              [20, 6],
              [31, 12],
              [31, 26],
              [20, 33],
              [9, 26],
            ]"
            :cx="pt[0]"
            :cy="pt[1]"
            r="4"
            fill="#fff"
          /></svg
        >Synaxis
      </div>
      <div class="navtitle">Workspace</div>
      <template v-for="(n, i) in nav" :key="n[0]">
        <div v-if="i === 8" class="navtitle bottom">Design review</div>
        <button
          :class="{
            nav: true,
            selected:
              n[0] === page ||
              (n[0] === 'session' && ['launch', 'supervision'].includes(page)),
          }"
          @click="go(n[0])"
        >
          <WorkspaceIcon :art="n[3]" :color="n[4]" :size="30" />{{ n[1]
          }}<em v-if="i === 3 && count">{{ count }}</em>
        </button>
      </template>
      <div class="foot">
        <i class="dot green"></i> Local network
        <small>Design preview · Sample data</small>
      </div>
    </aside>
    <main>
      <header>
        <button class="burger" @click="menu = true" aria-label="Navigation">
          <q-icon :name="hdIcon('menu')" /></button
        ><strong class="mobile">Synaxis</strong
        ><span class="crumb"
          >Workspace <q-icon :name="hdIcon('chevron-right')" />
          <b>{{ titles[page] }}</b></span
        ><span class="fill"></span
        ><button class="toplink" @click="go('flows')">
          <q-icon :name="hdIcon('split')" /> User flows</button
        ><button class="bell" aria-label="Inbox" @click="go('inbox')">
          <q-icon :name="hdIcon('mail')" /><em v-if="count">{{
            count
          }}</em></button
        ><HdAvatar name="K B" :size="36" />
      </header>
      <div class="content">
        <div class="heading">
          <div>
            <div class="eyebrow">
              {{
                ['profiles', 'factory'].includes(page)
                  ? 'Proposed workflow'
                  : page === 'flows'
                    ? 'Design review  /  01'
                    : page === 'session'
                      ? machines[job.host].name + '   /   ' + job.tool
                      : 'Harbour   /   Local workspace'
              }}
            </div>
            <h1>{{ page === 'session' ? job.title : titles[page] }}</h1>
          </div>
          <q-btn
            v-if="['overview', 'clients', 'session', 'history'].includes(page)"
            no-caps
            color="primary"
            :icon="hdIcon('add')"
            label="New session"
            @click="go('launch')"
          />
          <q-btn
            v-else-if="page === 'flows'"
            no-caps
            label="Reset demo"
            @click="reset()"
          />
          <q-btn
            v-else
            no-caps
            :icon="hdIcon('back')"
            label="Overview"
            @click="go('overview')"
          />
        </div>
        <template v-if="page === 'overview'">
          <div class="metrics">
            <button
              v-for="(m, i) in [
                [active.length, 'Live sessions', 'session'],
                [count, 'Awaiting you', 'inbox'],
                ['3 / 4', 'Clients online', 'clients'],
                ['28', 'Completed today', 'history'],
              ]"
              @click="go(m[2])"
            >
              <span>{{ m[1] }}</span
              ><strong>{{ m[0] }}</strong
              ><Spark v-if="i === 0 || i === 3" :seed="i + 1" />
              <div v-if="i === 2" class="bars">
                <i v-for="j in 4" :class="{ online: j < 4 }"></i>
              </div>
              <div v-if="i === 1" class="wait">
                <q-icon :name="hdIcon('hourglass')" />
              </div>
            </button>
          </div>
        </template>
        <div
          v-if="
            [
              'profiles',
              'overview',
              'clients',
              'launch',
              'session',
              'inbox',
              'tasks',
              'supervision',
              'factory',
            ].includes(page)
          "
          :class="['columns', page]"
        >
          <template v-if="page === 'overview'">
            <div>
              <section>
                <div class="sectionhead">
                  <h2>Live sessions</h2>
                  <span class="fill" /><small class="trendlabel"
                    >CPU · last 15 min</small
                  >
                </div>
                <button
                  class="sessionrow"
                  v-for="(s, i) in active"
                  @click="show(s)"
                >
                  <ProviderAvatar :tool="s.tool" /><span
                    ><b>{{ s.title }}</b
                    ><small
                      >{{ s.tool }} · {{ machines[s.host].name }} ·
                      {{ s.time }}</small
                    ></span
                  ><span :class="['pill', tone(s.status)]">{{ s.status }}</span
                  ><Spark :seed="i + 1" /><q-icon
                    :name="hdIcon('chevron-right')"
                  />
                </button>
              </section>
              <section>
                <div class="sectionhead">
                  <h2>Clients</h2>
                  <span class="fill" /><button
                    class="link"
                    @click="go('clients')"
                  >
                    Manage clients →
                  </button>
                </div>
                <div class="machinegrid">
                  <button
                    v-for="(m, i) in machines"
                    @click="
                      () => {
                        pick(i)
                        go('clients')
                      }
                    "
                  >
                    <b
                      ><i class="dot" :class="i < 3 ? 'green' : 'muted'" />{{
                        m.name
                      }}</b
                    ><small>{{ i < 3 ? m.cpu + '% CPU' : 'Offline' }}</small>
                  </button>
                </div>
              </section>
            </div>
            <div>
              <section>
                <div class="sectionhead">
                  <h2>Inbox</h2>
                  <em>{{ count }}</em
                  ><span class="fill" /><button
                    class="link"
                    @click="go('inbox')"
                  >
                    Open →
                  </button>
                </div>
                <button
                  class="event"
                  v-for="(t, i) in inboxItems"
                  @click="go(t[4])"
                >
                  <div>
                    <label>{{ t[0] }}</label
                    ><small>{{ t[3] }} ago</small>
                  </div>
                  <b>{{ t[1] }}</b
                  ><small>{{ t[2] }}</small>
                </button>
                <p v-if="!count">You’re all caught up.</p>
              </section>
              <section class="watch">
                <div class="sectionhead">
                  <h2>Quiet session</h2>
                  <i class="dot amber" />
                </div>
                <p>
                  <b>Update changelog</b> hasn’t produced output for 6 minutes.
                  It may still be working.
                </p>
                <q-btn
                  no-caps
                  label="Inspect session"
                  @click="
                    () => {
                      show(sessions.find((s) => s.title === 'Update changelog'))
                    }
                  "
                />
              </section>
            </div>
          </template>
          <template v-if="page === 'profiles'">
            <section>
              <div class="sectionhead">
                <h2>Local profiles</h2>
                <small>Across 3 clients</small>
              </div>
              <button
                v-for="(r, i) in profiles"
                :class="['machine', { chosen: person === i }]"
                @click="person = i"
              >
                <ProviderAvatar :tool="r.tool" />
                <div>
                  <b>{{ r.label }}</b
                  ><small>{{ machines[r.host].name }} · {{ r.tool }}</small>
                </div>
                <span class="fill"></span
                ><span :class="['pill', r.signed ? 'green' : 'amber']">{{
                  r.signed ? 'Signed in' : 'Sign in'
                }}</span>
              </button>
            </section>
            <section>
              <div class="sectionhead">
                <h2>{{ identity.tool }} / {{ identity.label }}</h2>
                <q-icon :name="hdIcon('lock')" size="21px" />
              </div>
              <div class="pad fields">
                <div class="line">
                  <WorkspaceIcon art="security" color="#2785cf" :size="50" />
                  <div>
                    <b>{{
                      identity.signed
                        ? 'Authenticated'
                        : 'Authentication needed'
                    }}</b
                    ><small
                      >{{ machines[identity.host].name }} ·
                      {{ identity.tool }}</small
                    >
                  </div>
                </div>
                <div>
                  <label>Client directory</label>
                  <div class="path">
                    ~/.synaxis/profiles/{{ identity.tool }}/{{ identity.label }}
                  </div>
                </div>
                <p>
                  Sign in through the provider’s CLI on
                  {{ machines[identity.host].name }}. Synaxis keeps the profile
                  files on that machine. Avoid sharing sign-in codes in messages
                  or tasks.
                </p>
                <div class="subtle">
                  Operating system keychains may still be shared. For separate
                  trust boundaries, use separate operating system accounts.
                </div>
                <q-btn
                  v-if="!identity.signed"
                  no-caps
                  color="primary"
                  label="Simulate sign-in"
                  @click="
                    () => {
                      identity.signed = true
                      notice('Demo profile signed in')
                    }
                  "
                />
                <q-btn
                  v-else
                  no-caps
                  color="primary"
                  label="Use this profile"
                  @click="
                    () => {
                      host = identity.host
                      tool = identity.tool
                      profile = identity.label
                      go('launch')
                    }
                  "
                />
              </div>
            </section>
          </template>
          <template v-if="page === 'clients'">
            <section>
              <div class="sectionhead">
                <h2>Connected machines</h2>
                <small>3 online</small>
              </div>
              <button
                v-for="(m, i) in machines"
                :class="['machine', { chosen: i === host }]"
                @click="pick(i)"
              >
                <WorkspaceIcon :art="m.art" :color="m.color" :size="48" /><span
                  ><b>{{ m.name }}</b
                  ><small>{{ m.os }}</small
                  ><small>{{ m.ip }}</small></span
                ><span class="fill" /><span
                  :class="['pill', i === 3 ? 'muted' : 'green']"
                  >{{ i === 3 ? 'Offline' : 'Online' }}</span
                >
              </button>
            </section>
            <section>
              <div class="sectionhead">
                <h2>{{ machines[host].name }}</h2>
                <small>{{
                  host === 3 ? 'Last seen 2h ago' : 'Connected · 8h 21m'
                }}</small>
              </div>
              <div class="pad">
                <div class="pair">
                  <label>Working directory</label
                  ><code>{{ machines[host].repo }}</code>
                </div>
                <div
                  class="usage"
                  v-for="(v, i) in [machines[host].cpu, machines[host].mem]"
                >
                  <b
                    >{{ i ? 'Memory' : 'CPU' }}
                    <span>{{
                      host === 3 ? 'Unavailable' : i ? v + ' / 32 GiB' : v + '%'
                    }}</span></b
                  >
                  <div>
                    <i :style="{ width: (i ? (v / 32) * 100 : v) + '%' }" />
                  </div>
                </div>
                <h3>Available harnesses</h3>
                <div class="line" v-for="t in machines[host].tools">
                  <ProviderAvatar :tool="t" /><b>{{ t }}</b
                  ><span class="fill" /><q-btn
                    no-caps
                    label="Launch"
                    :disable="host === 3"
                    @click="
                      () => {
                        tool = t
                        go('launch')
                      }
                    "
                  />
                </div>
                <div class="subtle">
                  <q-icon :name="hdIcon('lock')" /> Shell access disabled ·
                  <button class="link" @click="go('profiles')">
                    Manage profiles →
                  </button>
                </div>
              </div>
            </section>
          </template>
          <template v-if="page === 'launch'">
            <section>
              <div class="sectionhead">
                <h2>Session setup</h2>
                <small>Interactive CLI</small>
              </div>
              <div class="pad fields">
                <q-input outlined dense label="Session name" v-model="title" />
                <label>Client</label>
                <div class="picks">
                  <button
                    v-for="(m, i) in machines.slice(0, 3)"
                    :class="{ chosen: host === i }"
                    @click="pick(i)"
                  >
                    <i class="dot green" />{{ m.name
                    }}<small>{{ m.os.split(' · ')[0] }}</small>
                  </button>
                </div>
                <div class="two">
                  <q-select
                    outlined
                    dense
                    label="Harness"
                    :options="machines[host].tools"
                    v-model="tool"
                  /><q-input
                    outlined
                    dense
                    label="Isolated profile"
                    v-model="profile"
                  />
                </div>
                <div class="path">
                  <q-icon :name="hdIcon('lock')" /> ~/.synaxis/profiles/{{
                    tool
                  }}/{{ profile }}
                </div>
                <h3>{{ host ? 'Kernel limits' : 'Stop thresholds' }}</h3>
                <div class="two">
                  <q-input
                    outlined
                    dense
                    label="CPU (%)"
                    v-model="cpu"
                  /><q-input
                    outlined
                    dense
                    label="Memory (MiB)"
                    v-model="mem"
                  />
                </div>
                <small>{{
                  host
                    ? 'Linux cgroup limits apply to this process tree.'
                    : 'On macOS, sustained overuse stops the session. 100% CPU equals one core.'
                }}</small>
                <q-toggle
                  label="Notify me on exit via Pushover"
                  v-model="push"
                />
              </div>
            </section>
            <div>
              <section>
                <div class="sectionhead"><h2>Confirm launch</h2></div>
                <div class="pad">
                  <div class="line">
                    <WorkspaceIcon art="monitor" color="#168ede" :size="46" />
                    <div>
                      <b>{{ machines[host].name }}</b
                      ><small>{{ machines[host].ip }}</small>
                    </div>
                  </div>
                  <div
                    v-for="pair in [
                      ['Directory', machines[host].repo],
                      ['Tool', tool],
                      ['Profile', profile],
                      ['Exit alert', push ? 'Pushover' : 'Off'],
                    ]"
                    class="kv"
                  >
                    <small>{{ pair[0] }}</small
                    ><b>{{ pair[1] }}</b>
                  </div>
                  <q-btn
                    class="wide"
                    no-caps
                    color="primary"
                    :disable="!profile || host === 3"
                    :label="'Start on ' + machines[host].name"
                    @click="start"
                  />
                </div>
              </section>
              <p class="hint">
                The client launches the CLI in this directory. Authentication
                stays on the selected machine.
              </p>
            </div>
          </template>
          <template v-if="page === 'session'">
            <section :class="chat ? 'chat' : 'terminal'">
              <div class="tabbar">
                <div class="modes" role="group" aria-label="Session view">
                  <button :aria-pressed="!chat" @click="chat = false">
                    Terminal
                  </button>
                  <button :aria-pressed="chat" @click="chat = true">
                    Chat
                  </button>
                </div>
                <span class="fill" /><i
                  class="dot"
                  :class="tone(job.status)"
                />{{ job.status }}
              </div>
              <div class="switcher">
                <button
                  v-for="(s, i) in sessions"
                  @click="show(s)"
                  :class="{ current: i === focus }"
                >
                  {{ s.title }}
                </button>
              </div>
              <div v-if="chat" class="thread">
                <div class="bubble">
                  {{ job.title }}. Check the change against the existing tests.
                </div>
                <div class="author">
                  <ProviderAvatar :tool="job.tool" /> {{ job.tool }}
                  <small
                    >{{ machines[job.host].name }} · {{ job.profile }}</small
                  >
                </div>
                <p v-if="job.status === 'Quiet'">
                  I’m reading the release notes and package metadata. No new
                  output in 6 minutes.
                </p>
                <p v-else-if="job.status === 'Completed'">
                  All 28 checks passed. The longest retry delay I saw was 30
                  seconds.
                </p>
                <p v-else-if="job.status === 'Stopped'">
                  Session stopped by operator.
                </p>
                <p v-else-if="job.title === 'Run integration tests'">
                  The timeout, retry header, cancellation and delay cap checks
                  passed. I’m running the remaining integration checks.
                </p>
                <template v-else>
                  <p>
                    I found two places where we schedule a second request. I
                    capped the retry delay at <strong>30 seconds</strong> so it
                    can’t keep growing with every attempt.
                  </p>
                  <details :key="focus">
                    <summary>Updated src/http/retry.ts</summary>
                    <code
                      >const wait = Math.min(30000, delay * 2 ** attempt)</code
                    >
                  </details>
                  <p class="passed">✓ &nbsp; All 28 tests passed in 1.84s</p>
                  <p>
                    {{
                      job.status === 'Needs input'
                        ? 'I need your decision in the inbox before I continue.'
                        : 'I’m checking the change against the API contract now.'
                    }}
                  </p>
                </template>
                <div v-for="m in job.messages" class="bubble">{{ m }}</div>
              </div>
              <div v-else class="screen">
                <div class="dim">
                  {{ machines[job.host].repo }} &nbsp;·&nbsp;
                  {{ job.tool }} &nbsp;·&nbsp; {{ job.profile }}
                </div>
                <br />
                <div class="prompt">
                  › {{ job.title }}. Check the change against the existing
                  tests.
                </div>
                <br />
                <div v-if="job.status === 'Quiet'">
                  Reading release notes and package metadata…<br /><br /><span
                    class="dim"
                    >No new output in 6 minutes.</span
                  >
                </div>
                <div v-else-if="job.status === 'Completed'">
                  <span class="good">✓ All 28 checks passed</span><br />Highest
                  observed delay · 30 seconds<br />Test run completed.
                </div>
                <div v-else-if="job.status === 'Stopped'">
                  Session stopped by operator.
                </div>
                <div v-else-if="job.title === 'Run integration tests'">
                  <div class="good">
                    ✓ Connection timeout<br />✓ Retry after response header<br />✓
                    Cancel a queued request<br />✓ Delay capped at 30 seconds
                  </div>
                  <br />Running remaining integration checks…
                </div>
                <template v-else
                  ><div>
                    ● I found two paths that schedule a second request.<br />
                    &nbsp; I’ll check the retry delay before changing either.
                  </div>
                  <br />
                  <div class="dim">
                    Read &nbsp; src/http/retry.ts<br />
                    Read &nbsp; tests/retry.spec.ts
                  </div>
                  <br />
                  <div>
                    <span class="good">✓</span> Updated src/http/retry.ts
                  </div>
                  <div class="codeblock">
                    <span class="bad">− const wait = delay * 2 ** attempt</span
                    ><br /><span class="good"
                      >+ const wait = Math.min(30000, delay * 2 **
                      attempt)</span
                    >
                  </div>
                  <div>
                    <span class="good">✓</span> 28 tests passed &nbsp;
                    <span class="dim">1.84s</span>
                  </div>
                  <br />
                  <div>
                    {{
                      job.status === 'Stopped'
                        ? 'Session stopped.'
                        : job.status === 'Needs input'
                          ? 'Waiting for a decision in the inbox.'
                          : 'Checking the change against the API contract…'
                    }}
                  </div></template
                >
                <div v-for="m in job.messages" class="prompt">› {{ m }}</div>
              </div>
              <form v-if="chat" class="composer" @submit.prevent="send">
                <textarea
                  rows="2"
                  :disabled="['Stopped', 'Completed'].includes(job.status)"
                  :placeholder="'Message ' + job.tool + '…'"
                  aria-label="Message the session"
                  v-model="input"
                  @keydown.enter.exact="
                    !$event.isComposing && ($event.preventDefault(), send())
                  "
                ></textarea>
                <button
                  aria-label="Send"
                  :disabled="
                    !input.trim() ||
                    ['Stopped', 'Completed'].includes(job.status)
                  "
                >
                  ↑
                </button>
              </form>
              <div v-else class="entry">
                <b>›</b
                ><input
                  :disabled="['Stopped', 'Completed'].includes(job.status)"
                  placeholder="Message the session…"
                  v-model="input"
                  @keyup.enter="send"
                /><button aria-label="Send" @click="send">
                  <q-icon :name="hdIcon('enter')" />
                </button>
              </div>
            </section>
            <div>
              <section>
                <div class="sectionhead"><h2>Session details</h2></div>
                <div class="pad">
                  <div
                    class="kv"
                    v-for="p in [
                      ['Client', machines[job.host].name],
                      ['Profile', job.profile],
                      ['Elapsed', job.time],
                    ]"
                  >
                    <small>{{ p[0] }}</small
                    ><b>{{ p[1] }}</b>
                  </div>
                  <div
                    class="usage"
                    v-for="(x, i) in [job.cpu + '%', job.mem + ' GiB']"
                  >
                    <b
                      >{{ i ? 'Memory' : 'CPU' }} <span>{{ x }}</span></b
                    ><Spark :seed="i + 2" />
                  </div>
                  <q-btn
                    class="wide"
                    no-caps
                    :label="
                      monitored ? 'Edit supervision' : 'Set up supervision'
                    "
                    @click="go('supervision')"
                  />
                  <q-btn
                    flat
                    class="wide"
                    no-caps
                    color="negative"
                    :disable="['Stopped', 'Completed'].includes(job.status)"
                    :label="confirmStop ? 'Confirm stop' : 'Stop session'"
                    @click="
                      () => {
                        confirmStop
                          ? (job.status = 'Stopped')
                          : (confirmStop = true)
                      }
                    "
                  />
                </div>
              </section>
              <button class="link" @click="go('history')">
                View session history →
              </button>
            </div>
          </template>
          <template v-if="page === 'inbox'">
            <section>
              <div class="sectionhead">
                <h2>Awaiting you</h2>
                <em>{{ count }}</em>
              </div>
              <button
                v-for="t in inboxItems"
                :class="['event', { chosen: t[4] === 'inbox' }]"
                @click="go(t[4])"
              >
                <div>
                  <label>{{ t[0] }}</label
                  ><small>{{ t[3] }} ago</small>
                </div>
                <b>{{ t[1] }}</b
                ><small>{{ t[2] }}</small>
              </button>
              <p v-if="!count">No open requests.</p>
            </section>
            <section>
              <div class="sectionhead">
                <h2>Review API changes</h2>
                <span class="pill" :class="answered ? 'green' : 'amber'">{{
                  answered ? 'Answered' : 'Needs input'
                }}</span>
              </div>
              <div class="pad fields">
                <div class="line">
                  <ProviderAvatar tool="Claude Code" />
                  <div>
                    <b>Claude Code</b><small>Orion · review · 09:40</small>
                  </div>
                </div>
                <div class="question">
                  Should I keep the current response format for older clients,
                  or introduce the new error envelope in this patch?
                </div>
                <button
                  class="link"
                  @click="
                    () => {
                      show(
                        sessions.find((s) => s.title === 'Review API changes'),
                      )
                    }
                  "
                >
                  Inspect session →
                </button>
                <q-input
                  outlined
                  v-model="reply"
                  type="textarea"
                  label="Your reply"
                  :readonly="answered"
                />
                <small
                  >Shared with the requesting client, Orion. Do not include
                  credentials.</small
                >
                <div class="actions">
                  <q-btn
                    flat
                    no-caps
                    label="Decline"
                    :disable="answered"
                    @click="
                      () => {
                        reply = 'Declined'
                        answer()
                      }
                    "
                  /><q-btn
                    color="primary"
                    no-caps
                    :label="answered ? 'Answered' : 'Send reply'"
                    :disable="answered || !reply.trim()"
                    @click="answer"
                  />
                </div>
              </div>
            </section>
          </template>
          <template v-if="page === 'tasks'">
            <section>
              <div class="sectionhead">
                <h2>Test the retry patch</h2>
                <span
                  :class="[
                    'pill',
                    tone(approval === 'pending' ? 'Pending' : 'Done'),
                  ]"
                  >{{ approval }}</span
                >
              </div>
              <div class="pad">
                <div class="route">
                  <div>
                    <WorkspaceIcon art="monitor" color="#168ede" :size="52" /><b
                      >Atlas</b
                    ><small>Codex</small>
                  </div>
                  <div class="arrow">MCP<span>→</span></div>
                  <div>
                    <WorkspaceIcon art="vm" color="#00a294" :size="52" /><b
                      >Lyra</b
                    ><small>Hermes</small>
                  </div>
                </div>
                <h3>Requested work</h3>
                <p>
                  Run the integration suite against the retry patch. Verify that
                  the delay never exceeds 30 seconds and report any failing
                  cases.
                </p>
                <div class="subtle">
                  Approval puts the task in Lyra’s inbox. Launching a harness is
                  a separate step.
                </div>
                <div class="actions">
                  <template v-if="approval === 'pending'"
                    ><q-btn
                      flat
                      no-caps
                      label="Reject"
                      @click="approval = 'rejected'" /><q-btn
                      color="primary"
                      no-caps
                      label="Approve handoff"
                      @click="approval = 'approved'"
                  /></template>
                  <q-btn
                    v-else-if="approval === 'approved'"
                    no-caps
                    color="primary"
                    label="Configure run"
                    @click="
                      () => {
                        pick(2)
                        title = 'Test the retry patch'
                        go('launch')
                      }
                    "
                  />
                </div>
              </div>
            </section>
            <section>
              <div class="sectionhead">
                <h2>Publish test summary</h2>
                <span class="pill" :class="finished ? 'green' : 'amber'">{{
                  finished ? 'Shared' : 'Review'
                }}</span>
              </div>
              <div class="pad fields">
                <div class="line">
                  <ProviderAvatar tool="Hermes" />
                  <div>
                    <b>Lyra · Hermes</b><small>Integration suite · 09:33</small>
                  </div>
                </div>
                <p>
                  The run finished successfully. Review the output before
                  sharing a summary with Atlas.
                </p>
                <button class="link" @click="show(evidence)">
                  View output →</button
                ><q-input
                  type="textarea"
                  v-model="summary"
                  :readonly="finished"
                  outlined
                  label="Shared result"
                /><q-btn
                  no-caps
                  color="primary"
                  label="Publish result"
                  :disable="finished"
                  @click="
                    () => {
                      finished = true
                      notice('Summary shared with Atlas')
                    }
                  "
                />
              </div>
            </section>
          </template>
          <template v-if="page === 'supervision'">
            <section>
              <div class="sectionhead">
                <h2>{{ job.title }}</h2>
                <span class="pill green">Online</span>
              </div>
              <div class="pad fields">
                <h3>Activity</h3>
                <div class="two">
                  <q-input
                    outlined
                    dense
                    label="Quiet after (s)"
                    v-model="quiet"
                  /><q-input
                    outlined
                    dense
                    label="Summary every (s)"
                    v-model="interval"
                  />
                </div>
                <small
                  >Quiet sessions may still be working. Acknowledging an alert
                  silences it until output resumes.</small
                >
                <q-toggle
                  v-model="push"
                  label="Notify me on exit via Pushover"
                />
                <h3>Remote supervisor</h3>
                <div class="two">
                  <q-select
                    outlined
                    dense
                    label="Client"
                    v-model="supervisor"
                    :options="
                      machines
                        .slice(0, 3)
                        .filter((m) => m.name !== machines[job.host].name)
                        .map((m) => m.name)
                    "
                  /><q-select
                    outlined
                    dense
                    label="Harness"
                    v-model="reviewer"
                    :options="machines.find((m) => m.name === supervisor).tools"
                  />
                </div>
                <q-toggle
                  v-model="failOnly"
                  label="Only after an abnormal stop"
                />
                <q-input
                  outlined
                  type="textarea"
                  rows="3"
                  label="Context for the reviewer"
                  v-model="notes"
                />
              </div>
            </section>
            <section>
              <div class="sectionhead"><h2>What happens next</h2></div>
              <div class="pad">
                <div
                  class="timeline"
                  v-for="(v, i) in [
                    [
                      machines[job.host].name,
                      failOnly
                        ? 'Session fails or is interrupted.'
                        : 'Session exits for any reason.',
                    ],
                    [
                      supervisor,
                      reviewer +
                        ' runs one review using the outcome and your notes.',
                    ],
                    [
                      'You',
                      'Inspect the recommendation and decide whether to assign more work.',
                    ],
                  ]"
                >
                  <em>{{ i + 1 }}</em>
                  <div>
                    <b>{{ v[0] }}</b>
                    <p>{{ v[1] }}</p>
                  </div>
                </div>
                <div class="subtle">
                  <q-icon :name="hdIcon('lock')" /> The supervisor receives no
                  transcript. A review may incur provider charges.
                </div>
                <q-btn
                  color="primary"
                  class="wide"
                  no-caps
                  label="Save supervision"
                  @click="
                    () => {
                      monitored = true
                      go('session')
                      notice('Monitoring saved')
                    }
                  "
                />
              </div>
            </section>
          </template>
          <template v-if="page === 'factory'"
            ><section class="canvas">
              <div class="sectionhead">
                <h2>Release candidate</h2>
                <span :class="['pill', run ? 'green' : 'amber']">{{
                  run ? 'Running' : 'Paused for review'
                }}</span>
              </div>
              <div class="pad">
                <small>Run 024 · harbour / main · Started 09:08</small>
                <div class="pipeline">
                  <button
                    v-for="(s, i) in steps"
                    @click="selected = i"
                    :class="{ gate: i === 3, chosen: selected === i }"
                  >
                    <span class="step">{{ s[0] }}</span
                    ><span
                      ><b>{{ s[1] }}</b
                      ><small>{{ s[2] }} · {{ s[3] }}</small></span
                    ><span class="fill" /><span
                      :class="['pill', tone(run && i === 3 ? 'Done' : s[4])]"
                      >{{
                        run && i > 2 ? (i === 3 ? 'Done' : 'Running') : s[4]
                      }}</span
                    >
                  </button>
                </div>
              </div>
            </section>
            <section>
              <div class="sectionhead">
                <h2>Stage {{ steps[selected][0] }}</h2>
                <small>{{ steps[selected][2] }}</small>
              </div>
              <div class="pad fields">
                <h3>{{ steps[selected][1] }}</h3>
                <template v-if="selected === 3"
                  ><p>
                    All required checks passed. Review the test evidence and
                    approve the handoff to the summary agent.
                  </p>
                  <div>
                    <div
                      class="kv"
                      v-for="x in [
                        ['Unit tests', '28 / 28'],
                        ['Integration', '6 / 6'],
                        ['Changed files', '3'],
                        ['Elapsed', '34 min'],
                      ]"
                    >
                      <small>{{ x[0] }}</small
                      ><b>{{ x[1] }}</b>
                    </div>
                  </div>
                  <button class="link" @click="go('tasks')">
                    Review test summary →
                  </button>
                  <q-btn
                    no-caps
                    color="primary"
                    :disable="run"
                    :label="run ? 'Summary started' : 'Approve & continue'"
                    @click="run = true"
                  /><small
                    >This starts one more agent on Orion. Publishing a release
                    requires a separate decision.</small
                  ></template
                >
                <template v-else
                  ><p>
                    {{
                      [
                        'Define acceptance criteria and plan the patch.',
                        'Implement the approved plan in an isolated branch.',
                        'Run unit and integration checks.',
                        'Review the test evidence.',
                        'Prepare release notes using approved results.',
                      ][selected]
                    }}
                  </p>
                  <q-btn no-caps label="Back to review" @click="selected = 3"
                /></template>
              </div></section
          ></template>
        </div>
        <section v-if="page === 'history'">
          <div class="sectionhead">
            <h2>Recent sessions</h2>
            <q-input
              outlined
              dense
              placeholder="Search history"
              v-model="search"
              clearable
            />
          </div>
          <div
            class="historyrow"
            v-for="r in archived.filter((s) =>
              s
                .join(' ')
                .toLowerCase()
                .includes((search || '').toLowerCase()),
            )"
          >
            <ProviderAvatar :tool="r[1]" />
            <div>
              <b>{{ r[0] }}</b
              ><small>{{ r[1] }} · {{ r[2] }}</small>
            </div>
            <span :class="['pill', tone(r[3])]">{{ r[3] }}</span
            ><small>{{ r[5] }}</small
            ><small>{{ r[4] }}</small>
          </div>
          <p class="pad hint">
            History keeps session metadata and interval summaries. Terminal
            transcripts are excluded.
          </p>
        </section>
        <template v-if="page === 'flows'"
          ><section class="flowmap">
            <div class="sectionhead">
              <h2>Six paths through Synaxis</h2>
              <small>Choose any step to preview its screen</small>
            </div>
            <div class="flow" v-for="(f, i) in flows">
              <span class="step">0{{ i + 1 }}</span>
              <div>
                <b>{{ f[0] }}</b
                ><small>{{ f[1] }}</small>
              </div>
              <div class="pathway">
                <template v-for="(s, j) in f[2]"
                  ><span v-if="j">→</span
                  ><button
                    :class="{
                      gate: [
                        'Sign in',
                        'New session',
                        'Approval',
                        'Review gate',
                        'Send reply',
                        'Publish result',
                        'Follow-up',
                      ].includes(s),
                    }"
                    @click="go(f[3][j])"
                  >
                    {{ s }}
                  </button></template
                >
              </div>
            </div>
          </section>
          <div class="legend">
            <span><i class="dot amber" />Operator decision</span
            ><span><i class="dot blue" />Screen or action</span
            ><span class="fill" />Interactive concept · No live machines
          </div></template
        >
      </div>
    </main>
    <nav>
      <button
        v-for="n in [nav[0], nav[2], nav[3], nav[4]]"
        :class="{ here: page === n[0] }"
        @click="go(n[0])"
      >
        <q-icon :name="hdIcon(n[2])" />{{
          n[0] === 'tasks' ? 'Tasks' : n[1]
        }}</button
      ><button @click="menu = true">
        <q-icon :name="hdIcon('menu')" />More
      </button>
    </nav>
  </div>
</template>
