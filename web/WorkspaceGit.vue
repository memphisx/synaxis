<script setup>
import { computed, ref, watch, onUnmounted } from 'vue'
const props = defineProps({
  node: Object,
  path: String,
  api: Function,
  online: Boolean,
  inspectOnly: Boolean,
})
const emit = defineEmits(['choose'])
const pending = ref(''),
  issue = ref(''),
  result = ref(null),
  name = ref(''),
  operation = ref('')
const validName = computed(() =>
  /^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$/.test(name.value),
)
let timeout, expiry
onUnmounted(() => {
  clearTimeout(timeout)
  clearTimeout(expiry)
})
watch(
  () => props.node.Git,
  (next) => {
    if (
      !pending.value ||
      next?.Request !== pending.value ||
      next.Path !== props.path
    )
      return
    clearTimeout(timeout)
    pending.value = ''
    issue.value = next.Error
    result.value = next.Error ? null : next
    clearTimeout(expiry)
    expiry = setTimeout(() => {
      result.value = null
    }, 60000)
  },
)
async function request(action) {
  if (!props.online || pending.value) return
  const id = Array.from(crypto.getRandomValues(new Uint32Array(3))).join('-')
  operation.value = action
  pending.value = id
  issue.value = ''
  timeout = setTimeout(() => {
    pending.value = ''
    result.value = null
    issue.value =
      action === 'worktree'
        ? 'Result unavailable. Check the directory before retrying.'
        : 'Git request timed out.'
  }, 22000)
  try {
    await props.api({
      Action: 'git',
      Operation: action,
      Node: props.node.Name,
      WorkDir: props.path,
      ID: id,
      ...(action === 'worktree'
        ? { NewName: name.value, RequestID: result.value.Head }
        : {}),
    })
  } catch (e) {
    if (pending.value === id) {
      clearTimeout(timeout)
      pending.value = ''
      issue.value = e.message
    }
  }
}
</script>

<template>
  <section class="repository">
    <div class="row items-center justify-between">
      <strong>Git</strong>
      <q-btn
        dense
        flat
        no-caps
        color="primary"
        :label="result ? 'Refresh Git' : 'Inspect Git'"
        :disable="!online || !!pending"
        @click="request('status')"
      />
    </div>
    <p v-if="pending" role="status">
      {{
        operation === 'worktree' ? 'Creating worktree…' : 'Reading repository…'
      }}
    </p>
    <p v-if="issue" role="alert" class="text-negative">{{ issue }}</p>
    <template v-if="result?.Created">
      <p>Worktree created at {{ result.Created }}</p>
      <q-btn
        no-caps
        color="primary"
        label="Use new worktree"
        @click="emit('choose', result.Created)"
      />
    </template>
    <template v-else-if="result">
      <div>
        <strong>{{ result.Branch || 'Detached HEAD' }}</strong> ·
        <code>{{ result.Head.slice(0, 12) }}</code>
      </div>
      <div v-if="result.Conflicts" class="conflicts" role="alert">
        <strong>Unresolved merge conflicts</strong>
        <pre>{{ result.Conflicts }}</pre>
        Review these files before continuing work in this checkout.
      </div>
      <details v-if="!inspectOnly && result.Checkouts?.length">
        <summary>Other worktrees ({{ result.Checkouts.length }})</summary>
        <div v-for="tree in result.Checkouts" :key="tree.Path" class="checkout">
          <div>
            <b>{{ tree.Branch || 'Detached HEAD' }}</b> ·
            <code>{{ tree.Head.slice(0, 12) }}</code>
          </div>
          <div>{{ tree.Path }}</div>
          <q-btn
            flat
            dense
            no-caps
            color="primary"
            label="Use worktree"
            :disable="!online || !!pending"
            @click="emit('choose', tree.Path)"
          />
        </div>
      </details>
      <pre v-if="result.Status">{{ result.Status }}</pre>
      <p v-else>No changes reported</p>
      <details>
        <summary>Local branches</summary>
        <pre>{{ result.Branches || 'No local branches' }}</pre>
      </details>
      <details>
        <summary>Recent commits</summary>
        <pre>{{ result.History }}</pre>
      </details>
      <p v-if="result.Partial">
        Preview truncated. Check the repository for the full output.
      </p>
      <p class="text-caption">
        The tracked diff includes staged and unstaged changes. Connected
        operators can see it. Review only trusted repositories.
      </p>
      <q-btn
        v-if="!result.Diff"
        dense
        outline
        no-caps
        label="Show tracked diff"
        :disable="!online || !!pending"
        @click="request('diff')"
      />
      <p v-if="operation === 'diff' && !pending && !result.Diff">
        No tracked changes to show.
      </p>
      <pre
        v-if="result.Diff"
        class="patch"
      ><span v-for="(line,i) in result.Diff.split('\n')" :key="i" :class="{added:line.startsWith('+'),removed:line.startsWith('-')}">{{line+'\n'}}</span></pre>
      <details v-if="!inspectOnly && result.CanCreate">
        <summary>New worktree</summary>
        <q-input
          dense
          outlined
          label="Worktree name"
          v-model="name"
          maxlength="48"
          hint="Start with a letter or digit. Use letters, digits, - or _."
          :disable="!!pending"
        />
        <p v-if="validName">
          Create <code>synaxis/{{ name }}</code> at
          <code>{{ path }}-{{ name }}</code> from
          {{ result.Head.slice(0, 12) }}. Uncommitted changes stay in the
          original checkout.
        </p>
        <q-btn
          no-caps
          color="primary"
          label="Create worktree"
          :disable="!online || !!pending || !validName"
          @click="request('worktree')"
        />
      </details>
    </template>
  </section>
</template>
<style scoped>
.checkout,
.conflicts {
  padding: 10px;
  border-top: 1px solid var(--hd-c-divider);
}
.conflicts {
  border-left: 3px solid var(--q-negative);
}
.repository {
  margin: 10px 0;
  padding: 12px;
  background: var(--hd-c-pressed);
  border-radius: 12px;
  overflow-wrap: anywhere;
}
summary {
  padding: 10px 0;
  color: var(--hd-c-link);
  cursor: pointer;
  font-weight: 600;
}
pre {
  overflow: auto;
  max-height: 240px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 13px;
}
.patch {
  background: #101923;
  color: #deebfa;
  padding: 12px;
  border-radius: 8px;
}
.added {
  color: #94edbb;
}
.removed {
  color: #ffaaa3;
}
</style>
