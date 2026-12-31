<script setup>
import { computed } from 'vue'
import { reviewAction } from './reviewAction.js'
const props = defineProps({ task: Object, source: Object })
const emit = defineEmits(['open', 'navigate', 'profile'])
const next = computed(() => reviewAction(props.task, props.source))
const labels = {
  watching: 'Monitoring started',
  waiting: 'Review queued',
  dispatched: 'Review dispatched',
  running: 'Review started',
  review: 'Ready for review',
  failed: 'Review failed',
  completed: 'Summary saved',
  cancelled: 'Cancelled',
  skipped: 'Skipped',
  interrupted: 'Interrupted',
}
</script>
<template>
  <div class="review-history">
    <template v-if="next">
      <p>{{ next.message }}</p>
      <q-btn
        v-if="next.profile"
        flat
        dense
        no-caps
        color="primary"
        label="Check profile"
        @click="emit('profile', next.profile)"
      />
      <q-btn
        v-else-if="next.page"
        flat
        dense
        no-caps
        color="primary"
        :label="'Open ' + next.page"
        @click="emit('navigate', next.page)"
      />
      <q-btn
        v-else
        flat
        dense
        no-caps
        color="primary"
        label="Open source session"
        @click="emit('open')"
      />
    </template>
    <details v-if="task.ReviewLog?.length">
      <summary>Review history · {{ task.ReviewLog.length }}</summary>
      <ol>
        <li v-for="(entry, i) in task.ReviewLog" :key="i">
          <time :datetime="entry.At">{{
            new Date(entry.At).toLocaleString()
          }}</time>
          <span
            >{{ labels[entry.Status] || entry.Status }} ·
            {{ entry.Client }}</span
          >
        </li>
      </ol>
    </details>
  </div>
</template>
<style scoped>
.review-history {
  font-size: 14px;
  overflow-wrap: anywhere;
}
p {
  margin: 6px 0 0;
}
summary {
  color: var(--link);
  cursor: pointer;
  padding: 5px 0;
}
ol {
  padding: 0;
  margin: 0;
}
li {
  display: flex;
  gap: 4px 12px;
  flex-wrap: wrap;
  padding: 5px 0;
  border-top: 1px solid var(--line);
}
time {
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
</style>
