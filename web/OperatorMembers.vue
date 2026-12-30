<script setup>
import { ref, onMounted, computed } from 'vue'
import { Notify } from 'quasar'
const props = defineProps({ token: String })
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
    const response = await fetch('/auth/members', {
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
    people.value = await response.json()
    if (body) {
      Notify.create(body.Action === 'add' ? 'Account added' : 'Account removed')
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
    <small>OPERATOR ACCESS</small>
    <p>
      Viewers can read the entire dashboard, including live terminals and
      project instructions. Reviewers can also approve or reject existing tasks
      without editing them. Approval makes work available for clients to claim.
      Only the owner controls sessions and accounts.
    </p>
    <div
      v-for="person in people"
      :key="person.ID"
      class="row items-center q-gutter-sm"
    >
      <strong>{{ person.Username }}</strong
      ><span>{{ person.Role }}</span>
      <template v-if="deleting === person.ID">
        <q-btn flat no-caps label="Keep account" @click="deleting = ''" />
        <q-btn
          flat
          no-caps
          color="negative"
          label="Confirm account removal"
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
  </section>
</template>
<style scoped>
summary {
  cursor: pointer;
  color: var(--hd-c-link);
  margin: 14px 0;
}
.q-field {
  margin-top: 12px;
}
</style>
