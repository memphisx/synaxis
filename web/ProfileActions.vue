<script setup>
import { ref, watch, onUnmounted, computed } from 'vue'
import { harnessOptions } from './harnessOptions.js'
import { colors, profileDefaults, parseDefaults } from './profileDefaults.js'
import { Notify } from 'quasar'
const props = defineProps({
  api: Function,
  node: Object,
  tool: String,
  profile: String,
  known: Boolean,
  linked: Boolean,
  archived: Boolean,
  busy: Boolean,
})
const localProfile = computed(
  () => props.node.Machine?.LocalProfiles?.[props.tool],
)
const isLocal = computed(() => localProfile.value === props.profile)
const cli = computed(
  () =>
    ({ 'Claude Code': 'claude', Codex: 'codex', Hermes: 'hermes' })[props.tool],
)
const emit = defineEmits(['select'])
const confirmation = ref('')
const next = ref(''),
  operation = ref(''),
  request = ref(''),
  error = ref('')
const canRename = computed(
  () =>
    /^[a-zA-Z0-9_-]{1,48}$/.test(next.value) &&
    next.value.toLowerCase() !== props.profile.toLowerCase(),
)
const presets = computed(() => props.node?.Machine?.Presets?.[props.tool] || [])
const draft = ref({})
const servers = computed(
  () => props.node?.Machine?.MCPServers?.[props.tool] || [],
)
const choices = computed(() => [
  ...new Set([...servers.value, ...(draft.value.MCPServers || [])]),
])
function choosePreset(name) {
  draft.value.Preset = name
  draft.value.MCPServers = draft.value.MCPServers.filter((id) => id !== name)
}
function editDefaults() {
  const d = profileDefaults(props.node, props.tool, props.profile)
  draft.value = {
    Preset: d?.Preset || '',
    WatchSignIn: !!d?.WatchSignIn,
    StatusProvider: d?.StatusProvider || '',
    MCPServers: [...(d?.MCPServers || [])],
    Description: d?.Description || '',
    Model: d?.Model || '',
    Effort: d?.Effort || 'Default',
    Color: d?.Color || 'None',
    CPUPercent: String(d?.CPUPercent || ''),
    MemoryMiB: String(d?.MemoryMiB || ''),
  }
  operation.value = 'defaults'
}
const levels = computed(
  () => harnessOptions(props.node, props.tool, props.profile).efforts,
)
const defaults = computed(
  () =>
    (!draft.value.Preset || presets.value.includes(draft.value.Preset)) &&
    (draft.value.MCPServers || []).every((id) => servers.value.includes(id)) &&
    levels.value.includes(draft.value.Effort) &&
    parseDefaults(draft.value),
)
let timeout
onUnmounted(() => clearTimeout(timeout))
watch(
  () => props.node.ProfileResult,
  (result) => {
    if (!request.value || result?.Request !== request.value) return
    clearTimeout(timeout)
    request.value = ''
    error.value = result.Error
    if (error.value) return
    Notify.create('Profile updated on ' + props.node.Name)
    if (operation.value === 'rename') emit('select', next.value)
    operation.value = ''
  },
)
function prepareRemoval() {
  cancelEdit()
  operation.value = 'purge'
}
function cancelEdit() {
  confirmation.value = ''
  operation.value = ''
  error.value = ''
}
async function submit(action) {
  if (request.value || (props.busy && !action.startsWith('local-'))) return
  error.value = ''
  operation.value = action
  request.value = Array.from(crypto.getRandomValues(new Uint32Array(3))).join(
    '-',
  )
  timeout = setTimeout(() => {
    request.value = ''
    error.value =
      'No confirmation received. Check the profile list before retrying.'
  }, 12000)
  try {
    await props.api({
      Action: 'edit-profile',
      ID: request.value,
      Node: props.node.Name,
      Tool: props.tool,
      Profile: props.profile,
      Operation: action,
      ConfirmProfile: action === 'purge' ? confirmation.value : undefined,
      Defaults: action === 'defaults' ? defaults.value : undefined,
      NewName: action === 'rename' ? next.value : '',
    })
  } catch (e) {
    clearTimeout(timeout)
    request.value = ''
    error.value = e.message
  }
}
</script>
<template>
  <div class="q-mb-md">
    <p v-if="error" role="alert" class="text-negative">{{ error }}</p>
    <div
      v-if="
        node.LocalTerminal &&
        node.CanChooseLocalProfile &&
        (known || isLocal) &&
        !archived
      "
      class="row items-center q-gutter-x-sm"
    >
      <code>synaxis run {{ cli }}</code>
      <q-btn
        dense
        flat
        no-caps
        color="primary"
        :disable="!!request"
        :label="isLocal ? 'Clear CLI default' : 'Make CLI default'"
        @click="submit(isLocal ? 'local-reset' : 'local-default')"
      />
    </div>
    <template v-if="busy || linked">
      <p v-if="!linked">
        Close active sessions and finish sign-in checks before moving this
        profile.
      </p>
    </template>
    <template v-else-if="archived">
      <template v-if="operation === 'purge'">
        <p>
          Permanently remove the archived {{ tool }} profile
          <b>{{ profile }}</b> on {{ node.Name }}, including its local
          authentication files and settings. This cannot be undone. Cancel
          scheduled launches using this name first.
        </p>
        <q-input
          outlined
          dense
          v-model="confirmation"
          label="Type the archived profile name"
          autocomplete="off"
          :disable="!!request"
        />
        <div class="row q-gutter-sm q-mt-xs">
          <q-btn
            flat
            no-caps
            :disable="!!request"
            label="Keep archive"
            @click="cancelEdit"
          />
          <q-btn
            no-caps
            color="negative"
            label="Permanently remove profile"
            :disable="confirmation !== profile"
            :loading="!!request"
            @click="submit('purge')"
          />
        </div>
      </template>
      <div v-else class="row q-gutter-sm">
        <q-btn
          no-caps
          color="primary"
          label="Restore profile"
          :loading="!!request"
          @click="submit('restore')"
        />
        <q-btn
          v-if="node.CanPurge"
          no-caps
          flat
          color="negative"
          label="Remove archive"
          :disable="!!request"
          @click="prepareRemoval"
        />
      </div>
    </template>
    <q-btn
      v-else-if="!known"
      no-caps
      outline
      color="primary"
      label="Create profile"
      :loading="!!request"
      @click="submit('create')"
    />
    <template v-else>
      <div class="row q-gutter-sm">
        <q-btn
          v-if="node.CanSetDefaults"
          flat
          dense
          no-caps
          color="primary"
          label="Profile defaults"
          :disable="!!request"
          @click="editDefaults"
        />
        <q-btn
          flat
          dense
          no-caps
          color="primary"
          label="Rename profile"
          :disable="!!request || isLocal"
          @click="operation = 'rename'"
        />
        <q-btn
          flat
          dense
          no-caps
          label="Archive profile"
          :disable="!!request || isLocal"
          @click="operation = 'archive'"
        />
      </div>
      <p v-if="isLocal">
        Clear the CLI default before renaming or archiving this profile.
      </p>
      <div v-if="operation === 'defaults'" class="column q-gutter-md q-my-md">
        <p>
          Saved on this client and visible to operators. Keep credentials out of
          these fields. Leave fields blank to clear them.
        </p>
        <div v-if="node.CanWatchSignIn && tool === 'Hermes'">
          <q-input
            v-model="draft.StatusProvider"
            label="Provider to check"
            placeholder="e.g. nous"
            dense
            outlined
            maxlength="48"
            @update:model-value="
              (v) => {
                if (!v) draft.WatchSignIn = false
              }
            "
          />
          <p class="text-caption">
            Use the provider ID shown by Hermes. This controls sign-in checks
            only.
          </p>
          <div class="row q-gutter-xs">
            <q-btn
              v-for="id in ['nous', 'openai-codex', 'anthropic']"
              :key="id"
              outline
              dense
              no-caps
              :label="id"
              @click="draft.StatusProvider = id"
            />
          </div>
        </div>
        <q-checkbox
          v-if="
            node.CanWatchSignIn &&
            (['Claude Code', 'Codex'].includes(tool) || draft.StatusProvider)
          "
          dense
          v-model="draft.WatchSignIn"
          label="Check sign-in every 15 minutes and warn me in Inbox"
        />
        <div
          v-if="presets.length || draft.Preset"
          role="group"
          aria-label="Launch preset"
        >
          <div class="text-caption">Launch preset</div>
          <div class="row q-gutter-xs">
            <q-btn
              v-for="key in ['', ...presets]"
              :key="key"
              no-caps
              dense
              :flat="draft.Preset !== key"
              unelevated
              :color="draft.Preset === key ? 'primary' : undefined"
              :aria-pressed="draft.Preset === key"
              :label="key || 'Standard'"
              @click="choosePreset(key)"
            />
          </div>
          <div
            v-if="draft.Preset && !presets.includes(draft.Preset)"
            role="alert"
          >
            The preset {{ draft.Preset }} is unavailable. Choose a replacement.
          </div>
        </div>
        <div v-if="choices.length" role="group" aria-label="MCP servers">
          <div class="text-caption">
            MCP servers · {{ draft.MCPServers.length }} of 8 additional
          </div>
          <div class="row q-gutter-sm">
            <q-checkbox
              v-for="id in choices"
              :key="id"
              dense
              v-model="draft.MCPServers"
              :val="id"
              :disable="
                id === draft.Preset ||
                (draft.MCPServers.length >= 8 && !draft.MCPServers.includes(id))
              "
              :label="
                id +
                (id === draft.Preset
                  ? ' · included in preset'
                  : !servers.includes(id)
                    ? ' · unavailable, uncheck to save'
                    : '')
              "
            />
          </div>
          <p class="text-caption">
            Additional servers run in new sessions without changing the profile
            environment.
          </p>
        </div>
        <q-input
          outlined
          dense
          label="Profile description"
          maxlength="240"
          v-model="draft.Description"
        />
        <q-select
          outlined
          dense
          label="Profile colour"
          :options="['None', ...Object.keys(colors)]"
          v-model="draft.Color"
        />
        <q-input
          outlined
          dense
          label="Preferred model"
          maxlength="128"
          v-model="draft.Model"
        />
        <q-select
          v-if="levels.length > 1 || draft.Effort !== 'Default'"
          outlined
          dense
          label="Preferred effort"
          :options="levels"
          v-model="draft.Effort"
        />
        <q-input
          outlined
          dense
          label="Default CPU (%)"
          inputmode="numeric"
          v-model="draft.CPUPercent"
        />
        <q-input
          outlined
          dense
          label="Default memory (MiB)"
          inputmode="numeric"
          v-model="draft.MemoryMiB"
        />
        <p v-if="!defaults" role="alert">
          Check the description (240 bytes), model ID, effort and whole-number
          limits.
        </p>
        <div class="row q-gutter-xs">
          <q-btn
            no-caps
            color="primary"
            label="Save defaults"
            :disable="!defaults"
            :loading="!!request"
            @click="submit('defaults')"
          />
          <q-btn
            no-caps
            flat
            label="Cancel"
            :disable="!!request"
            @click="cancelEdit"
          />
        </div>
      </div>
      <template v-if="operation === 'rename' || operation === 'archive'">
        <p>
          Moving this profile ends chat continuation for its existing sessions.
          History and scheduled jobs keep the old name. Close other local tools
          using the profile first.
        </p>
        <q-input
          v-if="operation === 'rename'"
          outlined
          dense
          label="New profile name"
          v-model="next"
          maxlength="48"
          :disable="!!request"
        />
        <p v-else>
          Archive {{ profile }} on {{ node.Name }}? Its files and sign-in data
          stay on the client until restored or removed locally.
        </p>
        <q-btn
          no-caps
          color="primary"
          :label="'Confirm ' + operation"
          :loading="!!request"
          :disable="operation === 'rename' && !canRename"
          @click="submit(operation)"
        />
        <q-btn
          no-caps
          flat
          label="Cancel"
          :disable="!!request"
          @click="cancelEdit"
        />
      </template>
    </template>
  </div>
</template>
