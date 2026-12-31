<script setup>
import { apiFetch } from './access.js'
import { ref, onMounted, computed } from 'vue'
import { Notify } from 'quasar'
const props = defineProps({ token: String })
const keyName = ref(''),
  days = ref('7'),
  scope = ref('history'),
  issued = ref('')
const people = ref([]),
  busy = ref(false),
  problem = ref(''),
  name = ref(''),
  password = ref(''),
  role = ref('viewer'),
  deleting = ref('')
const valid = computed(
  () =>
    /^[a-zA-Z0-9_-]{1,48}$/.test(name.value) &&
    [...password.value.trim()].length >= 12,
)
async function load(body) {
  if (busy.value) return
  busy.value = true
  problem.value = ''
  try {
    const response = await apiFetch('/auth/members', {
      method: body ? 'POST' : 'GET',
      headers: {
        Authorization: 'Bearer ' + props.token,
        'X-Synaxis-Account': '1',
        'Content-Type': 'application/json',
      },
      body: body ? JSON.stringify(body) : undefined,
      cache: 'no-store',
    })
    if (!response.ok) {
      problem.value =
        response.status === 409
          ? 'Check the owner account, username and account limit, then refresh.'
          : 'Account update unavailable. Check your connection and access.'
      return
    }
    const rows = await response.json()
    issued.value = rows.find((r) => r.Key)?.Key || ''
    people.value = rows.map(({ ID, Username, Role, Expires }) => ({
      ID,
      Username,
      Role,
      Expires,
    }))
    if (body) {
      Notify.create(
        body.Action === 'issue'
          ? 'API key created'
          : body.Action === 'add'
            ? 'Account added'
            : 'Access removed',
      )
      password.value = name.value = deleting.value = ''
    }
  } catch {
    problem.value = 'Could not load account information.'
  } finally {
    busy.value = false
  }
}
onMounted(() => load())
</script>
<template>
  <section>
    <div>
      <h2>Operator access</h2>
      <p>
        Viewers can read the entire dashboard, including live terminals and
        project instructions. Reviewers can also approve or reject existing
        tasks without editing them. Approval makes work available for clients to
        claim. Only the owner controls sessions and accounts.
      </p>
    </div>
    <div class="controls">
      <div
        v-for="person in people"
        :key="person.ID"
        class="row items-center q-gutter-sm"
      >
        <strong>{{ person.Username }}</strong
        ><span>{{ person.Role }}</span>
        <span v-if="person.Expires"
          >API key · expires
          {{ new Date(person.Expires).toLocaleString() }}</span
        >
        <template v-if="deleting === person.ID">
          <q-btn flat no-caps label="Keep account" @click="deleting = ''" />
          <q-btn
            flat
            no-caps
            color="negative"
            :label="
              person.Expires
                ? 'Confirm key revocation'
                : 'Confirm account removal'
            "
            :disable="busy"
            @click="load({ Action: 'remove', ID: person.ID })"
          />
        </template>
        <q-btn
          v-else
          flat
          no-caps
          color="negative"
          :label="'Remove ' + person.Username"
          @click="deleting = person.ID"
        />
      </div>
      <details>
        <summary>Issue a read-only API key</summary>
        <p>
          History includes paths, labels and usage. Board access includes
          private project notes, tasks and results. Neither grants live terminal
          access. Use HTTPS and store the key privately.
        </p>
        <q-input
          v-model="keyName"
          dense
          outlined
          label="Key name"
          maxlength="48"
        />
        <q-select
          dense
          outlined
          label="Read scope"
          v-model="scope"
          :options="['history', 'board']"
        />
        <q-input
          dense
          outlined
          label="Expires in days"
          hint="1 to 90"
          v-model="days"
          inputmode="numeric"
        />
        <q-btn
          no-caps
          color="primary"
          label="Issue API key"
          :disable="
            busy ||
            !!issued ||
            !/^[A-Za-z0-9_-]{1,48}$/.test(keyName) ||
            !/^[1-9][0-9]?$/.test(days) ||
            Number(days) > 90
          "
          @click="
            load({
              Action: 'issue',
              Username: keyName,
              Role: scope,
              Days: Number(days),
            })
          "
        />
      </details>
      <div v-if="issued">
        <p>Save this key now. It will not be shown again.</p>
        <q-input
          outlined
          dense
          readonly
          label="Issued API key"
          :model-value="issued"
        />
        <q-btn flat no-caps label="Hide key" @click="issued = ''" />
      </div>
      <details>
        <summary>Add a dashboard account</summary>
        <q-input
          outlined
          dense
          autocomplete="off"
          label="New username"
          v-model="name"
          maxlength="48"
          hint="Letters, digits, underscores and hyphens"
        />
        <q-select
          dense
          outlined
          :options="['viewer', 'reviewer']"
          label="Account role"
          v-model="role"
        />
        <q-input
          outlined
          dense
          type="password"
          autocomplete="new-password"
          label="New account password"
          v-model="password"
          hint="At least 12 characters"
        />
        <q-btn
          color="primary"
          no-caps
          label="Create dashboard account"
          :disable="!valid || busy"
          @click="
            load({
              Action: 'add',
              Username: name,
              Password: password,
              Role: role,
            })
          "
        />
      </details>
      <p v-if="problem" role="alert">{{ problem }}</p>
      <q-btn
        flat
        no-caps
        label="Refresh accounts"
        :disable="busy"
        @click="load()"
      />
    </div>
  </section>
</template>
<style scoped>
.controls {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 6px;
}
.controls > .q-btn {
  justify-self: start;
}
summary {
  cursor: pointer;
  color: var(--hd-c-link);
  margin: 5px 0;
}
.q-field {
  margin-top: 12px;
}
</style>
