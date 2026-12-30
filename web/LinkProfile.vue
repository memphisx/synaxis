<script setup>
import { computed, ref } from 'vue'
import { copyText } from './copy.js'
const props = defineProps({
  client: String,
  tool: String,
  profile: String,
  linked: String,
})
const alias = ref('work'),
  folder = ref(''),
  system = ref(false)
const provider = computed(
  () =>
    ({ 'Claude Code': 'claude', Codex: 'codex', Hermes: 'hermes' })[props.tool],
)
const quote = (value) => "'" + value.replaceAll("'", "'\\''") + "'"
const command = computed(() => {
  if (!provider.value || !/^[a-zA-Z0-9_-]{1,48}$/.test(props.client)) return ''
  const base = [
    'synaxis',
    '-client',
    props.client,
    '-server',
    quote(location.origin),
  ]
  if (props.linked)
    return [...base, '-unlink', provider.value, props.profile.slice(4)].join(
      ' ',
    )
  if (!/^[a-zA-Z0-9_-]{1,44}$/.test(alias.value)) return ''
  if (
    !system.value &&
    (!folder.value.startsWith('/') || /[\x00-\x1f]/.test(folder.value))
  )
    return ''
  return [
    ...base,
    '-link',
    provider.value,
    alias.value,
    ...(system.value ? [] : [quote(folder.value)]),
  ].join(' ')
})
</script>
<template>
  <details>
    <summary>
      {{ linked ? 'Unlink this profile' : 'Link an existing profile' }}
    </summary>
    <template v-if="!linked">
      <p>
        Choose a folder on {{ client }}. The client uses your normal home
        directory. Operators can run {{ tool }} with this account.
      </p>
      <q-input
        outlined
        dense
        label="Link alias"
        v-model="alias"
        maxlength="44"
        hint="Letters, digits, underscores and hyphens"
      />
      <q-toggle label="Use system default" v-model="system" />
      <q-input
        v-if="!system"
        outlined
        dense
        label="Absolute provider directory"
        v-model="folder"
        placeholder="/Users/me/.claude-work"
      />
      <p v-else>Use ~/.{{ provider }} on this machine.</p>
    </template>
    <p v-else>
      Removing the link leaves the directory intact. Stop active sessions
      separately.
    </p>
    <template v-if="command">
      <p>
        Run on {{ client }} as the client user. Use the same server URL as the
        paired client.
      </p>
      <code>{{ command }}</code>
      <q-btn
        flat
        no-caps
        color="primary"
        label="Copy command"
        @click="copyText(command)"
      />
      <p v-if="!linked">
        Select ext-{{ alias }} once the list refreshes. Only the profile
        reference is registered.
      </p>
    </template>
  </details>
</template>
<style scoped>
summary {
  cursor: pointer;
  color: var(--hd-c-link);
  padding: 12px 0;
}
code {
  overflow-wrap: anywhere;
  user-select: all;
}
</style>
