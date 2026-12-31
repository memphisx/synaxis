<script setup>
import { ref, onUnmounted } from 'vue'
import { publicPulls } from './pullRequest.js'
import ChangePreview from './ChangePreview.vue'
const props = defineProps({ repository: String })
const items = ref(null),
  pr = ref(null),
  busy = ref(false),
  issue = ref('')
let request
onUnmounted(() => request?.abort())
async function load(number = null) {
  if (busy.value) return
  busy.value = true
  issue.value = ''
  pr.value = null
  if (number === null) items.value = null
  request = new AbortController()
  const timer = setTimeout(() => request.abort(), 15000)
  try {
    const result = await publicPulls(props.repository, number, request.signal)
    if (number === null) items.value = result
    else pr.value = result
  } catch (e) {
    issue.value = request.signal.aborted
      ? 'GitHub took too long to respond. Try again.'
      : e.message
  } finally {
    clearTimeout(timer)
    busy.value = false
  }
}
</script>
<template>
  <details class="public-pulls">
    <summary>Pull requests</summary>
    <small v-if="!items && !pr"
      >Loads public data directly from GitHub using the repository name. No
      Synaxis credentials are sent.</small
    >
    <div v-if="!pr">
      <q-btn
        dense
        flat
        color="primary"
        no-caps
        :disable="busy"
        :label="items ? 'Refresh pull requests' : 'Load open pull requests'"
        @click="load()"
      />
    </div>
    <p role="status" v-if="busy">Checking GitHub…</p>
    <p role="alert" v-if="issue">{{ issue }}</p>
    <template v-if="pr">
      <q-btn
        flat
        dense
        no-caps
        label="Back to pull requests"
        @click="pr = null"
      />
      <p>
        <strong>#{{ pr.number }} · {{ pr.state }} · {{ pr.title }}</strong
        ><br />{{ pr.branch }} → {{ pr.base }} ·
        <code>{{ pr.head.slice(0, 12) }}</code>
      </p>
      <b>Reviews</b>
      <p v-if="!pr.reviews.length">No submitted reviews in this preview.</p>
      <p v-for="review in pr.reviews" :key="review.id">
        {{ review.author }} ·
        {{ review.state.toLowerCase().replaceAll('_', ' ')
        }}{{ review.current ? '' : ' · earlier revision' }}<br />{{
          review.body
        }}
      </p>
      <b>Files · {{ pr.files.length }} of {{ pr.total }}</b>
      <details v-for="file in pr.files" :key="file.name">
        <summary>{{ file.name }} · +{{ file.plus }} −{{ file.minus }}</summary>
        <ChangePreview v-if="file.patch" :text="file.patch" />
        <small v-if="!file.patch || file.partial"
          >Full patch unavailable in this preview.</small
        >
      </details>
      <small
        >Preview includes up to 30 files and 30 reviews. GitHub may shorten
        patches.</small
      >
      <p>
        <a :href="pr.url" target="_blank" rel="noopener noreferrer"
          >Open full review on GitHub ↗</a
        >
      </p>
    </template>
    <template v-else-if="items && !busy">
      <p v-if="!items.length">No open pull requests.</p>
      <small v-else>Up to 20 recently updated pull requests</small>
      <button
        v-for="item in items"
        :key="item.number"
        type="button"
        @click="load(item.number)"
      >
        #{{ item.number }} · {{ item.title
        }}<small>{{ item.author }}{{ item.draft ? ' · Draft' : '' }}</small>
      </button>
    </template>
  </details>
</template>
<style scoped>
.public-pulls {
  overflow-wrap: anywhere;
  min-width: 0;
}
summary,
button:not(.q-btn),
a {
  cursor: pointer;
  color: var(--hd-c-link);
}
button:not(.q-btn) {
  display: block;
  width: 100%;
  background: transparent;
  border: 0;
  border-bottom: 1px solid var(--hd-c-border);
  text-align: left;
  font: inherit;
  padding: 6px 0;
}
.public-pulls small {
  display: block;
  font-size: 13px;
  font-weight: 400;
  line-height: 1.45;
  font-family: inherit;
  text-transform: none;
  letter-spacing: normal;
  color: var(--muted);
  margin-block: 4px;
}
details details {
  margin-block: 6px;
}
</style>
