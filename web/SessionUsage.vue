<script setup>
import { computed } from 'vue'
import { chart } from './resources.js'
const props = defineProps({ job: Object, online: Boolean })
const last = computed(() => props.job.samples.at(-1))
const metrics = computed(() =>
  [
    {
      key: 'cpu',
      label: 'CPU',
      value: (last.value?.cpu ?? props.job.CPU).toFixed(1) + '%',
      color: '#1384d6',
    },
    {
      key: 'memory',
      label: 'Memory',
      value: Math.round(last.value?.memory ?? props.job.RSS / 1024) + ' MiB',
      color: '#119b82',
    },
  ].map((metric) => ({ ...metric, ...chart(props.job.samples, metric.key) })),
)
</script>
<template>
  <div class="usage" v-if="job.Status === 'running' || last">
    <div class="text-caption">
      {{
        !online
          ? 'Offline · last reported'
          : job.Status === 'running'
            ? 'Live usage'
            : 'Final samples'
      }}
      · 2 min window
    </div>
    <div v-for="metric in metrics" :key="metric.key" class="metric">
      <div class="row justify-between">
        <b>{{ metric.label }}</b
        ><strong>{{ metric.value }}</strong>
      </div>
      <svg
        v-if="metric.points.length"
        viewBox="0 0 260 54"
        preserveAspectRatio="none"
        :style="{ color: metric.color }"
        aria-hidden="true"
      >
        <path
          vector-effect="non-scaling-stroke"
          d="M2 4H258 M2 27H258 M2 50H258"
          stroke="var(--hd-c-divider)"
          stroke-dasharray="3 3"
        />
        <path
          vector-effect="non-scaling-stroke"
          :d="metric.path"
          stroke="currentColor"
          stroke-width="2"
          fill="none"
          stroke-linejoin="round"
        />
        <circle
          :cx="metric.points.at(-1).x"
          :cy="metric.points.at(-1).y"
          r="2"
          fill="currentColor"
        />
      </svg>
      <div v-if="metric.points.length" class="text-caption">
        Peak
        {{
          metric.key === 'cpu'
            ? metric.peak.toFixed(1) + '%'
            : Math.round(metric.peak) + ' MiB'
        }}
      </div>
    </div>
  </div>
</template>
<style scoped>
.metric {
  margin-top: 12px;
  min-width: 0;
}
svg {
  display: block;
  width: 100%;
  height: 50px;
  max-width: 100%;
  margin-top: 6px;
}
</style>
