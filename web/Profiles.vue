<script setup>
import EmptyState from './EmptyState.vue'
import ProviderAvatar from './ProviderAvatar.vue'
import { computed, ref, watch } from 'vue'
import { colors, profileDefaults } from './profileDefaults.js'
import LinkProfile from './LinkProfile.vue'
import ProfileLogin from './ProfileLogin.vue'
import ProfileActions from './ProfileActions.vue'
import { Notify } from 'quasar'
const props = defineProps({
  initialClient: String,
  initialIssue: Object,
  owner: Boolean,
  api: Function,
  nodes: Object,
  connected: Boolean,
})
defineEmits(['open', 'pair'])
const clients = computed(() => Object.keys(props.nodes))
const client = ref(
  props.nodes[props.initialClient]
    ? props.initialClient
    : clients.value.find((name) => props.nodes[name].Online) ||
        clients.value[0],
)
const node = computed(() => props.nodes[client.value])
const tools = computed(() =>
  ['Codex', 'Claude Code', 'Hermes'].filter((tool) =>
    node.value?.Tools?.includes(tool),
  ),
)
const affected = tools.value.includes(props.initialIssue?.tool)
  ? props.initialIssue
  : null
const tool = ref(affected?.tool || tools.value[0])
const preparing = ref(false)
const emptyProfiles = computed(() =>
  clients.value.every((name) => {
    const machine = props.nodes[name].Machine
    return (
      machine?.Profiles &&
      [
        ...Object.values(machine.Profiles),
        ...Object.values(machine.Archived || {}),
      ].every((names) => !names?.length)
    )
  }),
)
const profile = ref(affected?.profile || 'default')
const defaults = computed(() =>
  profileDefaults(node.value, tool.value, profile.value),
)
const names = computed(() => node.value?.Machine?.Profiles?.[tool.value])
const archives = computed(
  () => node.value?.Machine?.Archived?.[tool.value] || [],
)
const archived = computed(() => archives.value.includes(profile.value))
const check = computed(() => {
  const state = node.value?.Check
  const latest = node.value?.SignIns?.find(
    (s) => s.Tool === tool.value && s.Profile === profile.value,
  )
  if (state?.Tool !== tool.value || state?.Profile !== profile.value)
    return latest
  if (
    !latest ||
    state.State === 'checking' ||
    Date.parse(state.At) >= Date.parse(latest.At)
  )
    return state
  return latest
})
const waiting = ref(false)
async function checkStatus() {
  waiting.value = true
  try {
    await props.api({
      Action: 'check-profile',
      Node: client.value,
      Profile: profile.value,
      Tool: tool.value,
    })
  } catch (e) {
    Notify.create(e.message)
  } finally {
    waiting.value = false
  }
}
const linked = computed(
  () => node.value?.Machine?.Links?.[tool.value]?.[profile.value],
)
const known = computed(() => names.value?.includes(profile.value))
const valid = computed(() => /^[a-zA-Z0-9_-]{1,48}$/.test(profile.value))
const sessions = computed(
  () =>
    node.value?.Sessions?.filter(
      (s) =>
        s.Tool === tool.value &&
        s.Profile === profile.value &&
        s.Status === 'running',
    ) || [],
)
watch(clients, (list) => {
  if (!list.includes(client.value)) client.value = list[0]
})
watch(client, () => {
  tool.value = tools.value[0]
  profile.value = 'default'
})
watch(tools, (list) => {
  if (!list.includes(tool.value)) tool.value = list[0]
})
watch(tool, () => {
  profile.value = 'default'
})
</script>
<template>
  <div class="profiles-page">
    <h1>Profiles</h1>
    <EmptyState
      v-if="!clients.length"
      title="No clients yet"
      message="Connect a machine to manage its harness profiles."
      :action="owner ? 'Pair a client' : ''"
      @create="$emit('pair')"
    />
    <EmptyState
      v-else-if="!preparing && emptyProfiles"
      title="No profiles yet"
      message="Create a profile or link an existing one to use your harness settings."
      :action="owner ? 'Set up a profile' : ''"
      @create="preparing = true"
    />
    <template v-else>
      <section>
        <h2>Local profiles</h2>
        <q-select
          outlined
          dense
          label="Client"
          v-model="client"
          :options="clients"
        />
        <q-select
          v-if="tools.length"
          outlined
          dense
          label="Harness"
          v-model="tool"
          :options="tools"
        />
        <p v-else-if="!node?.Machine?.APIModels">
          No supported harness reported on this client.
        </p>
        <template v-if="node?.Machine?.APIModels">
          <h3>Synaxis API</h3>
          <p v-for="(model, name) in node.Machine.APIModels" :key="name">
            {{ name }} · {{ model }}
          </p>
          <small
            >Managed on this worker. Select a profile in New session.</small
          >
        </template>
        <template v-if="tool">
          <small>PROFILE DIRECTORIES</small>
          <p v-if="!names">
            Profile list unavailable. Check the client version and directory
            permissions.
          </p>
          <p v-else-if="!names.length">No profiles reported yet.</p>
          <div class="choices local-profiles">
            <button
              v-for="name in names"
              :key="name"
              :aria-pressed="profile === name"
              @click="profile = name"
            >
              <ProviderAvatar :tool="tool" /><b>
                <span
                  aria-hidden="true"
                  v-if="colors[profileDefaults(node, tool, name)?.Color]"
                  :style="{
                    color: colors[profileDefaults(node, tool, name).Color],
                  }"
                  >● </span
                >{{ name }}
                {{
                  node?.Machine?.Links?.[tool]?.[name]
                    ? '· ' + node.Machine.Links[tool][name]
                    : ''
                }}
                <span v-if="node.Machine.LocalProfiles?.[tool] === name">
                  · CLI default</span
                >
              </b>
            </button>
          </div>
          <template v-if="archives.length">
            <small>ARCHIVED</small>
            <div class="choices">
              <button
                v-for="name in archives"
                :key="name"
                :aria-pressed="profile === name"
                @click="profile = name"
              >
                {{ name }}
              </button>
            </div>
          </template>
          <q-input
            dense
            outlined
            label="Profile name"
            v-model="profile"
            maxlength="48"
            hint="Use letters, digits, - or _"
            :error="!valid"
            error-message="Enter a valid profile name."
          />
          <LinkProfile
            v-if="node?.CanOpenProvider && !linked"
            :key="client + tool"
            :client="client"
            :tool="tool"
            :profile="profile"
          />
        </template>
      </section>
      <section v-if="tool && valid">
        <small>{{
          linked ||
          (archived
            ? 'ARCHIVED'
            : known
              ? 'EXISTING DIRECTORY'
              : 'PROFILE SETUP')
        }}</small>
        <h2>{{ tool }} · {{ profile }}</h2>
        <p v-if="!connected || !node?.Online">
          Client offline. Profile information may be out of date.
        </p>
        <p v-else-if="archived">Restore this profile to use it again.</p>
        <p v-else-if="known">This profile is stored on {{ client }}.</p>
        <p v-else>Setup creates the directory on {{ client }} if needed.</p>
        <p v-if="defaults?.Description">{{ defaults.Description }}</p>
        <ProfileActions
          v-if="owner && connected && node?.Online && node.CanEditProfiles"
          :linked="!!linked"
          :key="JSON.stringify([client, tool, profile])"
          :api="api"
          :node="node"
          :profile="profile"
          :tool="tool"
          :known="!!known"
          :archived="archived"
          :busy="!!sessions.length || node.Check?.State === 'checking'"
          @select="profile = $event"
        />
        <template v-if="!archived">
          <div class="login-actions" v-if="owner">
            <ProfileLogin
              v-if="node.CanProfileLogin"
              :key="JSON.stringify([client, tool, profile])"
              :api="api"
              :client="client"
              :tool="tool"
              :profile="profile"
              :linked="linked"
              :disabled="
                !connected || !node.Online || node.Check?.State === 'checking'
              "
            />
            <p v-else>
              Update the Synaxis client on {{ client }} to sign in here.
            </p>
          </div>
          <div
            v-if="
              known &&
              node.CanCheckProfile &&
              (tool !== 'Hermes' ||
                node.CanHermesUsage ||
                defaults?.StatusProvider)
            "
            class="check"
          >
            <q-btn
              flat
              color="primary"
              no-caps
              :label="
                tool === 'Hermes' && !defaults?.StatusProvider
                  ? 'Check usage'
                  : 'Check sign-in'
              "
              :loading="waiting || check?.State === 'checking'"
              :disable="
                !connected || !node.Online || node.Check?.State === 'checking'
              "
              @click="checkStatus"
            />
            <span v-if="check" role="status"
              >{{
                {
                  checking: 'Checking…',
                  confirmed: 'CLI confirmed sign-in',
                  expiring: 'Check provider sign-in before starting more work',
                  unconfirmed:
                    'Sign-in unconfirmed. Sign in again or check your provider configuration.',
                  usage: 'Provider usage received',
                  unavailable:
                    tool === 'Hermes'
                      ? 'Usage unavailable. Check the selected provider and sign-in.'
                      : 'Check unavailable. Verify the CLI is installed on this client.',
                }[check.State]
              }}
              · {{ new Date(check.At).toLocaleString() }}
              <span v-if="check.Expires">
                · Reported expiry
                {{ new Date(check.Expires).toLocaleString() }}</span
              ></span
            >
          </div>
          <div
            v-if="check?.Models?.length || check?.Quotas?.length"
            class="account-usage"
          >
            <details v-if="check.Models?.length">
              <summary>{{ check.Models.length }} models available</summary>
              <p>{{ check.Models.join(' · ') }}</p>
            </details>
            <div v-for="(quota, i) in check.Quotas" :key="i">
              <div class="row justify-between">
                <b
                  >{{
                    quota.Label
                      ? quota.Label
                      : quota.Minutes % 1440 === 0
                        ? quota.Minutes / 1440 + 'd'
                        : quota.Minutes % 60 === 0
                          ? quota.Minutes / 60 + 'h'
                          : quota.Minutes + 'm'
                  }}
                  · {{ quota.Used }}% used</b
                >
                <small v-if="quota.Observed"
                  >Last reported by Claude Code ·
                  {{ new Date(quota.Observed).toLocaleString() }}</small
                >
                <span v-if="quota.Reset"
                  >Resets {{ new Date(quota.Reset).toLocaleString() }}</span
                >
              </div>
              <progress
                :value="quota.Used"
                max="100"
                aria-label="Provider usage"
              />
            </div>
          </div>
          <q-btn
            color="primary"
            no-caps
            label="Prepare session"
            :disable="!connected || !node?.Online"
            @click="
              $emit('open', client, null, { tool, profile, defaults: true })
            "
          />
          <div
            v-if="connected && node?.Online && sessions.length"
            class="choices"
          >
            <q-btn
              v-for="s in sessions"
              :key="s.ID"
              flat
              color="primary"
              no-caps
              :label="'Open session · ' + s.ID.slice(-8)"
              @click="$emit('open', client, s.ID)"
            />
          </div>
          <LinkProfile
            v-if="linked"
            :client="client"
            :tool="tool"
            :profile="profile"
            :linked="linked"
          />
        </template>
      </section>
    </template>
  </div>
</template>
<style scoped>
.account-usage {
  display: grid;
  gap: 8px;
  margin: 12px 0;
  overflow-wrap: anywhere;
  font-size: 13px;
}
.account-usage progress {
  width: 100%;
  height: 8px;
  accent-color: var(--hd-c-link);
}
.account-usage summary {
  cursor: pointer;
  color: var(--hd-c-link);
}
.login-actions {
  margin: 14px 0;
}
.check {
  margin-bottom: 18px;
  font-size: 13px;
}
.profiles-page {
  grid-column: 1/-1;
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
  align-items: start;
  gap: 18px;
}
h1 {
  grid-column: 1/-1;
  margin-bottom: 0;
}
section {
  overflow-wrap: anywhere;
}
h2 {
  font-size: 20px;
  font-weight: 600;
  letter-spacing: normal;
  line-height: 1.4;
  margin: 12px 0;
}
.choices {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.choices button {
  background: var(--hd-c-surface);
  color: var(--hd-c-link);
  border: 1px solid currentColor;
  font: inherit;
  padding: 8px 14px;
  border-radius: 12px;
  cursor: pointer;
  max-width: 100%;
  overflow-wrap: anywhere;
}
.choices button[aria-pressed='true'] {
  color: white;
  background: #096bb1;
}
.choices .q-btn {
  max-width: 100%;
}
.q-field {
  margin: 18px 0;
}
small {
  display: block;
  margin-bottom: 12px;
}
hr {
  border: none;
  border-top: 1px solid var(--hd-c-divider);
  margin: 24px 0;
}
code {
  display: block;
  background: #111d28;
  color: #d9eeff;
  padding: 14px;
  border-radius: 10px;
  user-select: all;
  margin-bottom: 16px;
}
@media (max-width: 820px) {
  .profiles-page {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
