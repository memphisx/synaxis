<script setup>
import { computed, ref } from 'vue'
import ProviderAvatar from './ProviderAvatar.vue'
const props = defineProps({ client: Object, node: Object, api: Function })
const tools = [
  ['Codex', 'codex', 'https://developers.openai.com/codex/cli/'],
  ['Claude Code', 'claude', 'https://code.claude.com/docs/en/setup'],
  [
    'Hermes',
    'hermes',
    'https://hermesagent.com/docs/getting-started/installation',
  ],
]
const selected = ref(
  tools.find(([name]) => !props.client.tools.includes(name)) || tools[0],
)
const installed = computed(() => props.client.tools.includes(selected.value[0]))
const version = computed(() => props.client.host?.Versions?.[selected.value[0]])
const confirm = ref(''),
  problem = ref('')
const managed = computed(() =>
  props.node?.HarnessUpdaters?.includes(selected.value[0]),
)
const busy = computed(
  () =>
    !props.client.online ||
    !!props.node?.HarnessUpdate?.Running ||
    props.node?.Sessions?.some((s) => s.Status === 'running'),
)
function selectTool(tool) {
  selected.value = tool
  confirm.value = problem.value = ''
}
async function update() {
  const tool = confirm.value
  confirm.value = ''
  problem.value = ''
  try {
    await props.api({
      Action: 'update-harness',
      Node: props.client.name,
      Tool: tool,
    })
  } catch {
    problem.value =
      'Update unavailable. Check the client connection, local updater and active sessions.'
  }
}
</script>
<template>
  <details class="setup">
    <summary>Install or update a harness</summary>
    <div class="choices" role="group" aria-label="Harness setup">
      <button
        v-for="tool in tools"
        :key="tool[0]"
        type="button"
        :aria-pressed="selected[0] === tool[0]"
        @click="selectTool(tool)"
      >
        <ProviderAvatar :tool="tool[0]" />{{ tool[0] }}
      </button>
    </div>
    <p role="status">
      {{ client.name }} ·
      {{ client.online ? 'Current report' : 'Last report' }} ·
      {{
        installed ? version || 'Detected, version unknown' : 'Missing from PATH'
      }}
    </p>
    <p v-if="problem" role="alert">{{ problem }}</p>
    <p v-if="node?.HarnessUpdate?.Tool === selected[0]" role="status">
      {{ node.HarnessUpdate.Message }}
    </p>
    <template v-if="managed">
      <p v-if="confirm">
        Run the locally approved {{ confirm }} updater on {{ client.name }}? New
        sessions will wait until it finishes.
      </p>
      <q-btn
        no-caps
        color="primary"
        :disable="busy"
        :label="confirm ? 'Confirm update' : 'Update ' + selected[0]"
        @click="confirm ? update() : (confirm = selected[0])"
      />
      <q-btn flat no-caps v-if="confirm" label="Cancel" @click="confirm = ''" />
      <p v-if="busy">The client must be online and idle.</p>
    </template>
    <ol v-else>
      <li v-if="installed">
        Let active sessions finish before updating. Use the same package manager
        that installed the CLI.
      </li>
      <li>
        On {{ client.name }}, follow the
        <a :href="selected[2]" target="_blank" rel="noopener noreferrer"
          >{{ selected[0] }} CLI guide</a
        >
        as the user who runs Synaxis.
      </li>
      <li>
        Check <code>{{ selected[1] }} --version</code> and
        <code>synaxis doctor</code> in that user's shell.
      </li>
      <li>
        Restart the Synaxis client after sessions finish. Check the reported
        version here, then open Profiles to sign in.
      </li>
    </ol>
    <p v-if="!installed">
      If the command works in a terminal, check the PATH used by the client
      service before reinstalling.
    </p>
  </details>
</template>
<style scoped>
.choices,
button {
  display: flex;
  align-items: center;
  gap: 6px;
}
.choices {
  flex-wrap: wrap;
  margin: 10px 0;
}
button {
  font: inherit;
  color: inherit;
  background: transparent;
  border: 1px solid var(--line);
  border-radius: 10px;
  padding: 5px 9px;
  cursor: pointer;
}
button[aria-pressed='true'] {
  background: var(--tint);
  border-color: var(--link);
}
a {
  color: var(--link);
}
ol {
  padding-left: 20px;
  max-width: 68ch;
}
li + li {
  margin-top: 6px;
}
p,
ol {
  margin: 8px 0;
  overflow-wrap: anywhere;
}
</style>
