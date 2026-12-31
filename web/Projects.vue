<script setup>
import EmptyState from './EmptyState.vue'
import { ref, computed } from 'vue'
import ProjectNotes from './ProjectNotes.vue'
import ProjectSpend from './ProjectSpend.vue'
import { Notify } from 'quasar'
const props = defineProps({
  projects: Array,
  spend: Map,
  historyError: String,
  workflows: Array,
  nodes: Object,
  connected: Boolean,
  save: Function,
  saveNote: Function,
})
defineEmits(['launch', 'plan', 'inspect'])
const draft = ref(null),
  busy = ref(false),
  archived = ref(false),
  query = ref('')
const clients = computed(() => Object.keys(props.nodes))
const visible = computed(() =>
  props.projects.filter(
    (p) =>
      p.Archived === archived.value &&
      [p.Name, p.Goal, p.Repository]
        .join(' ')
        .toLowerCase()
        .includes(query.value.toLowerCase()),
  ),
)
function reveal(id) {
  const p = props.projects.find((p) => p.ID === id)
  if (!p) return
  archived.value = p.Archived
  query.value = p.Name
}
defineExpose({ reveal })
function begin(p) {
  draft.value = p
    ? { ...p, Team: (p.Team || []).map((t) => ({ ...t })) }
    : {
        Name: '',
        Goal: '',
        Instructions: '',
        Repository: '',
        Team: [],
        BudgetUSD: 0,
      }
}
function add() {
  draft.value.Team.push({
    Role: '',
    Tool: 'Codex',
    Profile: 'default',
    Client: clients.value[0] || '',
    WorkDir: '',
    Model: '',
  })
}
const size = (s) => new TextEncoder().encode(s).length
const valid = computed(() => {
  const p = draft.value
  return (
    p &&
    p.Name.trim() &&
    size(p.Name) <= 100 &&
    p.Goal.trim() &&
    size(p.Goal) <= 4096 &&
    size(p.Instructions) <= 4096 &&
    size(p.Repository) <= 512 &&
    Number(p.BudgetUSD) >= 0 &&
    (!p.EnforceBudget || Number(p.BudgetUSD) > 0) &&
    Number(p.BudgetUSD) <= 1e9 &&
    p.Team.every(
      (t, i) =>
        t.Role.trim() &&
        size(t.Role) <= 80 &&
        !p.Team.slice(0, i).some(
          (r) => r.Role.toLowerCase() === t.Role.toLowerCase(),
        ) &&
        t.Client &&
        /^[a-zA-Z0-9_-]{1,48}$/.test(t.Profile) &&
        (!t.WorkDir || t.WorkDir.startsWith('/')) &&
        (!t.Model || /^[a-zA-Z0-9][a-zA-Z0-9._:/+-]{0,127}$/.test(t.Model)),
    )
  )
})
async function submit() {
  if (!valid.value || busy.value) return
  busy.value = true
  try {
    await props.save({
      ...draft.value,
      Notes: undefined,
      PriorBriefs: undefined,
      BudgetUSD: Number(draft.value.BudgetUSD),
    })
    archived.value = !!draft.value.Archived
    draft.value = null
  } catch {
    Notify.create(
      'Project could not be saved. Check the fields or reopen the latest version.',
    )
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="projects">
    <div class="row items-center justify-between">
      <h1>Projects</h1>
      <q-btn
        v-if="!draft && projects.length"
        no-caps
        color="primary"
        label="New project"
        :disable="!connected"
        @click="begin()"
      />
    </div>
    <section v-if="draft">
      <div class="fields">
        <q-input
          dense
          outlined
          label="Project name"
          maxlength="100"
          v-model="draft.Name"
        />
        <q-input
          dense
          outlined
          label="Repository reference"
          maxlength="512"
          v-model="draft.Repository"
        />
        <q-input
          dense
          outlined
          type="number"
          min="0"
          label="Budget target (USD)"
          v-model="draft.BudgetUSD"
        />
      </div>
      <q-input
        outlined
        autogrow
        label="Project goal"
        maxlength="4096"
        v-model="draft.Goal"
      />
      <q-input
        outlined
        autogrow
        label="Shared instructions"
        maxlength="4096"
        v-model="draft.Instructions"
      />
      <details v-if="draft.PriorBriefs?.length">
        <summary>Previous project instructions</summary>
        <p>
          Restoring a revision replaces the goal, repository and instructions in
          this draft. Review before saving.
        </p>
        <section v-for="brief in draft.PriorBriefs" :key="brief.Revision">
          <b
            >Project revision {{ brief.Revision }} ·
            {{ new Date(brief.At).toLocaleString() }}</b
          >
          <p>{{ brief.Repository }}</p>
          <p>{{ brief.Goal }}</p>
          <p style="white-space: pre-wrap">{{ brief.Instructions }}</p>
          <q-btn
            no-caps
            flat
            label="Restore into draft"
            @click="
              Object.assign(draft, {
                Goal: brief.Goal,
                Instructions: brief.Instructions,
                Repository: brief.Repository,
              })
            "
          />
        </section>
      </details>
      <q-toggle
        label="Block new workflow work at target"
        v-model="draft.EnforceBudget"
      />
      <p v-if="draft.EnforceBudget">
        Enter a positive USD target. At the target, approvals, task claims and
        launches pause. Running work continues. Missing prices and expired
        history can leave gaps.
      </p>
      <p>
        Visible to operators. Keep secrets out of project text. Archiving leaves
        existing workflows active.
      </p>
      <h2>Team</h2>
      <div v-for="(role, i) in draft.Team" :key="i" class="fields member">
        <q-input
          dense
          outlined
          v-model="role.Role"
          maxlength="80"
          label="Role"
        />
        <q-select
          dense
          outlined
          v-model="role.Client"
          :options="clients"
          label="Machine"
        />
        <q-select
          dense
          outlined
          v-model="role.Tool"
          :options="['Codex', 'Claude Code', 'Hermes']"
          label="Harness"
        />
        <q-input
          dense
          outlined
          v-model="role.Profile"
          maxlength="48"
          label="Profile"
        />
        <q-input
          dense
          outlined
          v-model="role.Model"
          maxlength="128"
          label="Model override"
        />
        <q-input
          dense
          outlined
          v-model="role.WorkDir"
          label="Working directory"
        />
        <q-btn
          flat
          no-caps
          label="Remove role"
          @click="draft.Team.splice(i, 1)"
        />
      </div>
      <q-btn
        flat
        color="primary"
        no-caps
        label="Add role"
        :disable="draft.Team.length >= 24 || !clients.length"
        @click="add"
      />
      <q-toggle v-if="draft.ID" label="Archived" v-model="draft.Archived" />
      <p v-if="!valid">
        Provide a name and goal. Give each role a distinct name, machine,
        profile and valid optional settings.
      </p>
      <div class="row q-gutter-sm">
        <q-btn
          no-caps
          color="primary"
          label="Save project"
          :loading="busy"
          :disable="!connected || !valid"
          @click="submit"
        />
        <q-btn
          flat
          no-caps
          label="Cancel"
          :disable="busy"
          @click="draft = null"
        />
      </div>
    </section>
    <EmptyState
      v-else-if="!projects.length"
      title="No projects yet"
      message="Create a project to group workflows, notes and team roles."
      action="New project"
      :disabled="!connected"
      @create="begin()"
    />
    <template v-else>
      <div class="row items-center q-gutter-md">
        <q-input
          class="col"
          dense
          outlined
          label="Find projects"
          v-model="query"
        />
        <q-toggle label="Archived" v-model="archived" />
      </div>
      <p v-if="!visible.length">No projects match these filters.</p>
      <section v-for="p in visible" :key="p.ID">
        <div class="row items-center justify-between">
          <h2>{{ p.Name }}</h2>
          <q-btn dense flat no-caps label="Edit project" @click="begin(p)" />
        </div>
        <small
          >{{ p.Repository }}
          {{ p.BudgetUSD ? ' · $' + p.BudgetUSD + ' target' : '' }}</small
        >
        <p>{{ p.Goal }}</p>
        <ProjectSpend :total="spend.get(p.ID)" :error="historyError" />
        <ProjectNotes
          :project="p"
          :flows="workflows.filter((w) => w.ProjectID === p.ID)"
          :save="saveNote"
          :connected="connected"
        />
        <details v-if="p.Instructions">
          <summary>Shared instructions</summary>
          <p>{{ p.Instructions }}</p>
        </details>
        <div
          v-for="role in p.Team"
          class="member row items-center justify-between"
          :key="role.Role"
        >
          <div>
            <b>{{ role.Role }}</b
            ><br />{{ role.Client }} · {{ role.Tool }} / {{ role.Profile
            }}<br />{{ role.WorkDir }}
          </div>
          <q-btn
            flat
            no-caps
            color="primary"
            label="Prepare session"
            :disable="
              p.Archived ||
              !connected ||
              !nodes[role.Client]?.Online ||
              !nodes[role.Client]?.Tools?.includes(role.Tool)
            "
            @click="$emit('launch', role, p)"
          />
        </div>
        <div class="row q-gutter-sm">
          <q-btn
            v-if="!p.Archived"
            outline
            no-caps
            label="Plan workflow"
            color="primary"
            @click="$emit('plan', p)"
          />
          <q-btn
            v-for="flow in workflows.filter((w) => w.ProjectID === p.ID)"
            :key="flow.ID"
            flat
            no-caps
            :label="
              flow.Name +
              ' · ' +
              flow.tasks.filter((t) => t.Status === 'completed').length +
              '/' +
              flow.tasks.length
            "
            @click="$emit('inspect', flow.ID)"
          />
        </div>
      </section>
    </template>
  </div>
</template>
<style scoped>
.projects {
  max-width: 1050px;
  overflow-wrap: anywhere;
  margin: auto;
}
section {
  display: grid;
  gap: 16px;
  margin: 18px 0;
  padding: 20px;
  border: 1px solid var(--hd-c-divider);
  background: var(--hd-c-surface);
  border-radius: 16px;
}
.fields {
  display: grid;
  gap: 12px;
  grid-template-columns: repeat(auto-fit, minmax(min(210px, 100%), 1fr));
}
.member {
  padding: 14px 0;
  border-top: 1px solid var(--hd-c-divider);
}
h2 {
  font: 600 20px/1.4 var(--hd-font-family-base);
  margin: 0;
}
p {
  white-space: pre-wrap;
}
summary {
  cursor: pointer;
  color: var(--hd-c-link);
}
</style>
