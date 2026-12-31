<script setup>
import { ref, watch, onUnmounted } from 'vue'
import { accessIssue, checkAccess } from './access.js'
import { copyText } from './copy.js'
defineProps({ draft: String })
const checking = ref(false)
const problem = ref('')
const reload = () => location.reload()
async function retry() {
  if (checking.value) return
  checking.value = true
  problem.value = ''
  try {
    if ((await checkAccess()) && accessIssue.value === 'gateway')
      accessIssue.value = ''
    else
      problem.value =
        'Access is still unavailable. Finish signing in or check your connection.'
  } finally {
    checking.value = false
  }
}
watch(accessIssue, () => {
  problem.value = ''
})
function checkVisible() {
  if (!document.hidden && !accessIssue.value) void checkAccess()
}
const timer = setInterval(checkVisible, 60000)
document.addEventListener('visibilitychange', checkVisible)
window.addEventListener('online', checkVisible)
onUnmounted(() => {
  clearInterval(timer)
  document.removeEventListener('visibilitychange', checkVisible)
  window.removeEventListener('online', checkVisible)
})
</script>
<template>
  <q-dialog
    persistent
    :model-value="!!accessIssue"
    aria-labelledby="access-title"
  >
    <q-card class="access-notice">
      <q-card-section>
        <h2 id="access-title">
          {{
            accessIssue === 'account'
              ? 'Synaxis session expired'
              : 'Sign-in required'
          }}
        </h2>
        <p v-if="accessIssue === 'gateway'">
          Sign in opens a new tab. Once you reach Synaxis, return here and
          choose Check access to resume.
        </p>
        <p v-else>
          Refresh to sign back into Synaxis. Your running sessions will
          continue.
        </p>
        <p>
          Refresh clears unsent drafts. Check your last action before retrying
          it.
        </p>
        <q-btn
          v-if="draft"
          flat
          dense
          no-caps
          label="Copy draft"
          @click="copyText(draft)"
        />
        <p v-if="problem" role="alert">{{ problem }}</p>
      </q-card-section>
      <q-card-actions align="right">
        <q-btn flat no-caps label="Refresh" @click="reload" />
        <template v-if="accessIssue === 'gateway'">
          <q-btn
            flat
            no-caps
            label="Check access"
            :loading="checking"
            @click="retry"
          />
          <q-btn
            unelevated
            no-caps
            color="primary"
            href="/"
            target="_blank"
            rel="noopener noreferrer"
            label="Sign in"
          />
        </template>
      </q-card-actions>
    </q-card>
  </q-dialog>
</template>
<style scoped>
.access-notice {
  width: 26rem;
  max-width: 94vw;
  padding: 6px;
  border-radius: 16px;
}
h2 {
  font:
    600 20px/1.3 'Open Sans',
    sans-serif;
  margin: 0 0 12px;
}
p {
  margin: 8px 0;
  line-height: 1.5;
}
.q-card__actions {
  gap: 6px;
  flex-wrap: wrap;
}
@media (max-width: 480px) {
  .q-card__actions {
    display: grid;
    grid-template-columns: 1fr 1fr;
  }
  .q-card__actions :deep(.q-btn) {
    margin: 0;
    min-height: 44px;
    padding-inline: 6px;
  }
  .q-card__actions :deep(.q-btn:last-child) {
    grid-column: 1 / -1;
  }
}
</style>
