<script setup>
import { ref, computed, nextTick } from 'vue'
import { Notify } from 'quasar'
import { Terminal } from '@xterm/xterm'
const key = ref(''),
  nodes = ref(null),
  name = ref(''),
  id = ref(''),
  tool = ref(''),
  profile = ref('default'),
  error = ref(''),
  screen = ref()
const node = computed(() => nodes.value?.[name.value])
const job = computed(() => node.value?.Sessions?.find((s) => s.ID === id.value))
const online = (n) => n && Date.now() - Date.parse(n.Seen) < 5000
const reload = () => location.reload()
let terminal,
  offset = 0,
  selected = '',
  queue = Promise.resolve(),
  connecting = false
async function api(command) {
  const res = await fetch('/api', {
    headers: { Authorization: 'Bearer ' + key.value },
    method: command ? 'POST' : 'GET',
    body: command ? JSON.stringify(command) : undefined,
  })
  if (!res.ok)
    throw Error(
      res.status === 401
        ? 'Check your operator key'
        : 'Command rejected · check client and profile',
    )
  return res.text()
}
function send(Action, Input = '') {
  const command = {
    Action,
    Input,
    Node: name.value,
    ID: id.value,
    Tool: tool.value,
    Profile: profile.value,
  }
  queue = queue
    .then(async () => {
      const result = await api(command)
      if (Action === 'start' && name.value === command.Node) id.value = result
    })
    .catch((e) => Notify.create(e.message))
}
function choose(n) {
  name.value = n.Name
  tool.value = n.Tools?.[0] || ''
  id.value = n.Sessions?.at(-1)?.ID || ''
}
async function poll() {
  if (connecting) return
  connecting = true
  try {
    const data = JSON.parse(await api())
    for (const n of Object.values(data))
      for (const s of n.Sessions || []) {
        if (
          s.Status !== 'running' &&
          nodes.value?.[n.Name]?.Sessions?.find((old) => old.ID === s.ID)
            ?.Status === 'running'
        )
          Notify.create(n.Name + ' · ' + s.Tool + ' · ' + s.Status)
      }
    nodes.value = data
    error.value = ''
    if (!node.value && Object.keys(data).length) choose(Object.values(data)[0])
    await nextTick()
    const s = job.value
    const sessionKey = s ? JSON.stringify([name.value, s.ID]) : ''
    if (selected !== sessionKey) {
      terminal?.dispose()
      terminal = null
      selected = sessionKey
    }
    if (s) {
      if (!terminal) {
        terminal = new Terminal({
          cols: 100,
          rows: 30,
          fontSize: 13,
          theme: {
            background: '#101923',
            foreground: '#e0e8ef',
            cursor: '#69e0bf',
          },
        })
        terminal.open(screen.value)
        offset = s.Offset
        const owner = name.value
        terminal.onData((input) => {
          if (
            name.value === owner &&
            job.value?.ID === s.ID &&
            job.value.Status === 'running'
          )
            send('input', input)
        })
        terminal.focus()
      }
      const bytes = Uint8Array.from(atob(s.Output || ''), (c) =>
        c.charCodeAt(0),
      )
      if (offset < s.Offset) {
        terminal.reset()
        offset = s.Offset
      }
      if (offset < s.Offset + bytes.length)
        terminal.write(bytes.slice(offset - s.Offset))
      offset = s.Offset + bytes.length
    }
  } catch (e) {
    error.value = e.message
  }
  connecting = false
  if (nodes.value) setTimeout(poll, 350)
}
</script>
<template>
  <header>
    <b><span>⠿</span> Synaxis</b> Control plane
    <q-btn v-if="nodes" flat no-caps label="Disconnect" @click="reload()" />
  </header>
  <form v-if="!nodes" @submit.prevent="poll">
    <small>OPERATOR ACCESS</small>
    <h1>Connect to Synaxis</h1>
    <q-input
      outlined
      type="password"
      v-model="key"
      label="Operator key"
      class="q-mb-md"
    />
    <q-btn
      color="primary"
      unelevated
      no-caps
      type="submit"
      label="Connect"
      class="full-width"
    />
  </form>
  <p v-if="error" class="text-negative text-center">{{ error }}</p>
  <main v-if="nodes">
    <aside>
      <small>CLIENTS · {{ Object.keys(nodes).length }}</small>
      <p v-if="!node">Waiting for a client to connect…</p>
      <q-btn
        flat
        no-caps
        align="left"
        v-for="n in nodes"
        :key="n.Name"
        :class="{ active: n.Name === name }"
        @click="choose(n)"
      >
        <i :class="{ up: online(n) }"></i>{{ n.Name }} ·
        {{ online(n) ? 'online' : 'offline' }}</q-btn
      >
      <template v-if="node">
        <small>NEW SESSION</small>
        <q-select
          outlined
          dense
          v-model="tool"
          label="Harness"
          :options="node.Tools || []"
        />
        <q-input outlined dense label="Profile" v-model="profile" />
        <q-btn
          unelevated
          no-caps
          color="primary"
          label="+ Start session"
          :disable="!online(node) || !node.Tools?.includes(tool) || !profile"
          @click="send('start')"
        />
        <small>SESSIONS</small>
        <q-btn
          flat
          no-caps
          align="left"
          v-for="s in node.Sessions"
          :key="s.ID"
          :class="{ active: id === s.ID }"
          @click="id = s.ID"
          ><i :class="{ up: s.Status === 'running' }"></i>{{ s.Tool }} /
          {{ s.Profile }} · {{ s.ID.slice(-4) }}</q-btn
        >
      </template>
    </aside>
    <section>
      <div v-if="job" class="row items-center q-gutter-sm">
        <h1 class="col">{{ job.Tool }} · {{ job.Profile }}</h1>
        {{ job.Status }} · {{ job.CPU.toFixed(1) }}% CPU ·
        {{ Math.round(job.RSS / 1024) }} MiB
        <q-btn
          outline
          no-caps
          color="negative"
          label="Stop"
          v-if="job.Status === 'running'"
          @click="send('stop')"
        />
      </div>
      <h1 v-else>{{ node ? 'Start a session' : 'No clients connected' }}</h1>
      <div class="console" ref="screen" v-show="job"></div>
      <p v-if="!job">
        {{
          node
            ? 'Choose a harness and profile on the left.'
            : 'Launch the Synaxis client on a machine to see its available tools.'
        }}
      </p>
    </section>
  </main>
</template>
<style>
body {
  background: var(--hd-c-bg);
  color: var(--hd-c-fg);
  font: var(--hd-font-size-default) var(--hd-font-family-base);
}
header {
  display: flex;
  gap: 24px;
  align-items: center;
  background: var(--hd-c-surface);
  padding: 16px 5%;
  border-bottom: 1px solid var(--hd-c-divider);
}
header b {
  font-size: 22px;
  margin-right: 6px;
}
header span,
small {
  color: var(--hd-c-link);
}
header button {
  margin-left: auto;
}
form,
aside,
section {
  background: var(--hd-c-surface);
  border: 1px solid var(--hd-c-divider);
  padding: 24px;
  border-radius: 14px;
}
form {
  margin: 14vh auto;
  width: min(420px, 94%);
}
main {
  display: grid;
  grid-template-columns: 280px minmax(0, 1fr);
  gap: 22px;
  margin: 32px auto;
  width: 94%;
  max-width: 1350px;
}
aside {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
small {
  font-weight: 700;
  letter-spacing: 1.5px;
  font-size: 11px;
}
aside small:not(:first-child) {
  margin-top: 20px;
}
aside .active {
  background: var(--hd-c-pressed);
  color: var(--hd-c-link);
}
aside .q-btn {
  overflow-wrap: anywhere;
}
i {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--hd-c-fg-disabled);
  margin-right: 8px;
}
.up {
  background: var(--q-positive);
}
h1 {
  font: 600 23px var(--hd-font-family-base);
  margin: 12px 0 20px;
}
.console {
  background: #101923;
  padding: 14px;
  border-radius: 9px;
  overflow: auto;
  margin-top: 16px;
}
.xterm {
  min-width: 800px;
}
@media (max-width: 820px) {
  main {
    grid-template-columns: minmax(0, 1fr);
  }
  header {
    gap: 8px;
  }
}
</style>
