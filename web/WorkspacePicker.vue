<script setup>
import WorkspaceGit from './WorkspaceGit.vue'
import { recentWorkspaces, withinRoot } from './workspaces.js'
import { computed, onUnmounted, ref, watch } from 'vue'
import { Notify } from 'quasar'
const props = defineProps({
  node: Object,
  api: Function,
  online: Boolean,
  valid: Boolean,
})
const path = defineModel()
const open = ref(false),
  query = ref(''),
  pending = ref(''),
  page = ref(null),
  issue = ref('')
const cloning = ref('')
const key = 'synaxis.workspaces.' + props.node.Name
function saved() {
  try {
    const list = JSON.parse(localStorage.getItem(key))
    return Array.isArray(list)
      ? list
          .filter((v) => typeof v === 'string' && v.startsWith('/'))
          .slice(0, 20)
      : []
  } catch {
    return []
  }
}
const bookmarks = ref(saved())
const available = computed(() =>
  bookmarks.value.filter((p) => withinRoot(p, props.node.LaunchRoot)),
)
const recent = computed(() =>
  recentWorkspaces(props.node).filter((p) => !available.value.includes(p)),
)
function toggle() {
  const next = bookmarks.value.includes(path.value)
    ? bookmarks.value.filter((p) => p !== path.value)
    : [path.value, ...bookmarks.value].slice(0, 20)
  try {
    localStorage.setItem(key, JSON.stringify(next))
    bookmarks.value = next
  } catch {
    Notify.create('Browser storage unavailable.')
  }
}
let timeout
onUnmounted(() => clearTimeout(timeout))
watch(
  () => props.node.Workspace,
  (result) => {
    if (!pending.value || result?.Request !== pending.value) return
    clearTimeout(timeout)
    pending.value = ''
    issue.value = result.Error
    if (!issue.value) {
      page.value = result
      query.value = ''
    }
  },
)
watch(
  () => props.node.Git,
  (result) => {
    if (!cloning.value || result?.Request !== pending.value) return
    clearTimeout(timeout)
    pending.value = ''
    cloning.value = ''
    issue.value = result.Error
    if (!issue.value && result.Created) choose(result.Created)
  },
)
async function browse(relative = '', remote = '') {
  if (pending.value || !props.online) return
  const id = Array.from(crypto.getRandomValues(new Uint32Array(3))).join('-')
  cloning.value = remote
  pending.value = id
  issue.value = ''
  open.value = true
  timeout = setTimeout(
    () => {
      pending.value = ''
      issue.value = remote
        ? 'Clone status unknown. Refresh the workspace root before retrying.'
        : 'Directory request timed out. Try again.'
      cloning.value = ''
    },
    remote ? 130000 : 10000,
  )
  try {
    await props.api({
      Node: props.node.Name,
      ...(remote
        ? {
            Action: 'git',
            Operation: 'clone-remote',
            NewName: remote,
            WorkDir: props.node.LaunchRoot,
          }
        : { Action: 'browse', WorkDir: relative }),
      ID: id,
    })
  } catch (e) {
    if (pending.value === id) {
      clearTimeout(timeout)
      pending.value = ''
      cloning.value = ''
      issue.value = e.message
    }
  }
}
const dirs = computed(() =>
  (page.value?.Dirs || []).filter((d) =>
    d.Name.toLowerCase().includes(query.value.toLowerCase()),
  ),
)
function choose(dir) {
  path.value = dir
  open.value = false
}
</script>
<template>
  <div class="picker">
    <div class="row items-center q-gutter-sm">
      <q-btn
        v-if="node.CanBrowse"
        dense
        flat
        no-caps
        color="primary"
        label="Browse workspaces"
        :disable="!online || !!pending"
        @click="browse()"
      />
      <q-btn
        v-if="path && valid"
        dense
        flat
        no-caps
        :label="
          bookmarks.includes(path) ? 'Remove bookmark' : 'Bookmark in browser'
        "
        @click="toggle"
      />
    </div>
    <template
      v-for="[title, paths] in [
        ['Bookmarked workspaces', available],
        ['Recent workspaces', recent],
      ]"
      :key="title"
    >
      <div
        v-if="paths.length"
        class="quick-paths"
        role="group"
        :aria-label="title"
      >
        <button
          v-for="dir in paths"
          :key="dir"
          @click="choose(dir)"
          :aria-pressed="path === dir"
        >
          {{ dir }}
        </button>
      </div></template
    >
    <section v-if="open" class="directory">
      <div class="row justify-between items-center">
        <b>{{ node.Name }} · Workspaces</b>
        <q-btn dense flat no-caps label="Close browser" @click="open = false" />
      </div>
      <p v-if="pending" role="status">
        {{ cloning ? `Cloning ${cloning}…` : 'Reading directories…' }}
      </p>
      <p v-if="issue" role="alert" class="text-negative">{{ issue }}</p>
      <template v-if="page && !pending">
        <p>{{ page.Path }}</p>
        <details v-if="!page.Relative && node.GitRemotes?.length">
          <summary>Clone a repository</summary>
          <p>
            Select a repository approved on this machine. Cloning creates a
            folder here and selects it as your workspace.
          </p>
          <q-btn
            v-for="alias in node.GitRemotes"
            :key="alias"
            dense
            flat
            no-caps
            color="primary"
            :label="'Clone ' + alias"
            :disable="!online || page.Dirs?.some((d) => d.Name === alias)"
            @click="browse('', alias)"
          />
        </details>
        <WorkspaceGit
          v-if="page.Repository && node.GitMode"
          :key="page.Path"
          :node="node"
          :path="page.Path"
          :online="online"
          :api="api"
          @choose="choose"
        />
        <div class="row items-center q-gutter-sm">
          <q-btn
            v-if="page.Relative"
            dense
            flat
            no-caps
            label="Up one level"
            :disable="!online"
            @click="browse(page.Relative.split('/').slice(0, -1).join('/'))"
          />
          <q-btn
            dense
            color="primary"
            no-caps
            label="Use this directory"
            @click="choose(page.Path)"
          />
        </div>
        <q-input
          outlined
          dense
          label="Filter folders"
          v-model="query"
          type="search"
        />
        <div class="dirs">
          <button
            type="button"
            v-for="d in dirs"
            :key="d.Name"
            :disabled="!online"
            @click="browse([page.Relative, d.Name].filter(Boolean).join('/'))"
          >
            <span>{{ d.Name }}</span
            ><small v-if="d.Git">Git</small><span aria-hidden="true">›</span>
          </button>
          <p v-if="!dirs.length">No matching folders.</p>
        </div>
        <small v-if="page.Partial"
          >Partial listing. Enter the full path manually for other
          directories.</small
        >
      </template>
    </section>
  </div>
</template>
<style scoped>
.directory {
  padding: 14px;
  border: 1px solid var(--hd-c-divider);
  border-radius: 14px;
  overflow-wrap: anywhere;
}
.directory p,
.picker .q-field {
  margin: 10px 0;
}
.dirs {
  max-height: 230px;
  overflow: auto;
}
.dirs button {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px;
  border: none;
  background: none;
  color: inherit;
  cursor: pointer;
  text-align: left;
}
.dirs button:hover,
.dirs button:focus-visible {
  background: var(--hd-c-pressed);
}
.dirs button span:first-child {
  flex: 1;
  overflow-wrap: anywhere;
}
.dirs small {
  color: var(--hd-c-link);
}
</style>
