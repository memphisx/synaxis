<script setup>
import ChangePreview from './ChangePreview.vue'
import { computed, ref, watch, onUnmounted } from 'vue'
const props = defineProps({
  node: Object,
  path: String,
  api: Function,
  online: Boolean,
  inspectOnly: Boolean,
  launch: Object,
  sources: { type: Array, default: () => [] },
  review: Object,
  summary: String,
  busy: Boolean,
})
const emit = defineEmits(['choose', 'publish'])
const branch = ref(null)
function chooseBase(tip, source = '') {
  branch.value = tip
  sourceID.value = source
}
const pending = ref(''),
  issue = ref(''),
  result = ref(null),
  name = ref(
    props.launch
      ? 'stage-' +
          props.launch.Workflow.Number +
          '-' +
          props.launch.ID.slice(-8)
      : '',
  ),
  sourceID = ref(props.sources.length === 1 ? props.sources[0].ID : ''),
  operation = ref('')
const validName = computed(() =>
  /^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$/.test(name.value),
)
const source = computed(() =>
  props.sources.find((t) => t.ID === sourceID.value),
)
const bases = computed(() => [
  { label: 'Current repository HEAD', value: '' },
  ...props.sources.map((t) => ({
    label:
      'Stage ' +
      t.Workflow.Number +
      ' · ' +
      t.To +
      ' · ' +
      t.Handoff.Head.slice(0, 12),
    value: t.ID,
  })),
])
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
    branch.value = null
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
    issue.value = ['worktree', 'clone-local'].includes(action)
      ? 'Result unavailable. Check the directory before retrying.'
      : 'Git request timed out.'
  }, 22000)
  try {
    await props.api({
      Action: 'git',
      Operation:
        action === 'worktree' && branch.value
          ? 'branch-worktree'
          : action === 'worktree' && source.value
            ? 'stage-worktree'
            : action,
      ...(action === 'worktree' && branch.value
        ? { BaseCommit: branch.value.Head, BranchRef: branch.value.Branch }
        : {}),
      Parent: props.review?.SessionID,
      TaskID: props.launch?.ID || props.review?.ID,
      RequestID: action === 'stage-diff' ? result.value.Head : undefined,
      SourceTask: source.value?.ID,
      Node: props.node.Name,
      WorkDir: props.path,
      ID: id,
      ...(['worktree', 'clone-local'].includes(action)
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
        operation === 'clone-local'
          ? 'Cloning local repository…'
          : operation === 'worktree'
            ? 'Creating worktree…'
            : 'Reading repository…'
      }}
    </p>
    <p v-if="issue" role="alert" class="text-negative">{{ issue }}</p>
    <template v-if="result?.Created">
      <p>
        {{ operation === 'clone-local' ? 'Independent clone' : 'Worktree' }}
        created at {{ result.Created }}
      </p>
      <q-btn
        no-caps
        color="primary"
        :label="
          operation === 'clone-local' ? 'Use new clone' : 'Use new worktree'
        "
        @click="emit('choose', result.Created, source, result.Head)"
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
        v-if="operation !== 'diff' || !result.Diff"
        dense
        outline
        no-caps
        label="Show tracked diff"
        :disable="!online || !!pending"
        @click="request('diff')"
      />
      <q-btn
        v-if="review?.BaseCommit"
        dense
        outline
        no-caps
        label="Show committed stage diff"
        :disable="!online || !!pending"
        @click="request('stage-diff')"
      />
      <p v-if="operation === 'stage-diff' && !pending">
        Committed changes · {{ review.BaseCommit.slice(0, 12) }} →
        {{ result.Head.slice(0, 12)
        }}<span v-if="!result.Diff"> · No changes</span>
      </p>
      <p v-if="operation === 'diff' && !pending && !result.Diff">
        No tracked changes to show.
      </p>
      <ChangePreview v-if="result.Diff && !pending" :text="result.Diff" />
      <div v-if="review">
        <p v-if="result.Status || result.Conflicts">
          Commit or resolve the remaining changes and refresh Git to hand off
          this checkout.
        </p>
        <template v-else>
          <p>
            Include this inspected commit with the summary. Later stages can
            start from it if the destination repository has the commit.
          </p>
          <q-btn
            color="primary"
            no-caps
            label="Publish with commit"
            :disable="
              !online ||
              busy ||
              !!pending ||
              !summary?.trim() ||
              node.Git?.Request !== result.Request
            "
            @click="emit('publish', result.Request)"
          />
        </template>
      </div>
      <details v-if="!inspectOnly && result.CanClone && !launch">
        <summary>Independent local clone</summary>
        <p>
          Copy committed files and Git history into a separate repository with
          no remotes. Local edits and untracked files stay here.
        </p>
        <q-input
          dense
          outlined
          label="Clone name"
          v-model="name"
          maxlength="48"
          hint="Start with a letter or digit. Use letters, digits, - or _."
          :disable="!!pending"
        />
        <p v-if="validName">
          Create <code>synaxis/{{ name }}</code> at
          <code>{{ path }}-{{ name }}</code> from
          {{ result.Head.slice(0, 12) }}.
        </p>
        <q-btn
          no-caps
          color="primary"
          label="Create independent clone"
          :disable="!online || !!pending || !validName"
          @click="request('clone-local')"
        />
      </details>
      <details v-if="!inspectOnly && result.CanCreate">
        <summary>New worktree</summary>
        <div
          class="branch-options"
          v-if="sources.length || (!launch && result.BranchTips?.length)"
          role="group"
          aria-label="Start worktree from"
        >
          <strong>Start from</strong>
          <button
            type="button"
            v-for="base in bases"
            :key="base.value"
            :disabled="!!pending"
            :aria-pressed="!branch && sourceID === base.value"
            @click="chooseBase(null, base.value)"
          >
            {{ base.label }}
          </button>
          <template v-if="!launch">
            <button
              type="button"
              v-for="tip in result.BranchTips"
              :key="tip.Branch"
              :disabled="!!pending"
              :aria-pressed="branch?.Branch === tip.Branch"
              @click="chooseBase(tip)"
            >
              {{ tip.Branch }} · {{ tip.Head.slice(0, 12) }}
            </button>
          </template>
        </div>
        <p v-if="source">Published result · {{ source.Result }}</p>
        <p v-if="source && result.CanImport">
          If the commit is missing, this client will fetch it from its
          configured local repository.
        </p>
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
          {{
            (branch?.Head || source?.Handoff.Head || result.Head).slice(0, 12)
          }}. Uncommitted changes stay in the original checkout.
        </p>
        <q-btn
          no-caps
          color="primary"
          label="Create worktree"
          :disable="
            !online || !!pending || !validName || (!!sourceID && !source)
          "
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
.branch-options {
  display: grid;
  gap: 4px;
  max-height: 180px;
  overflow: auto;
  margin-block: 8px;
}
.branch-options button {
  font: inherit;
  text-align: left;
  background: transparent;
  color: inherit;
  border: 1px solid transparent;
  border-radius: 8px;
  padding: 4px 8px;
  overflow-wrap: anywhere;
  cursor: pointer;
}
.branch-options button[aria-pressed='true'] {
  color: var(--q-primary);
  border-color: currentColor;
}
</style>
