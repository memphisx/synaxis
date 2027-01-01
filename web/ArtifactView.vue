<script setup>
import { computed, ref, watch, nextTick } from 'vue'
import Papa from 'papaparse'
import DOMPurify from 'dompurify'
import MessageText from './MessageText.vue'
const props = defineProps({ item: Object })
const lang = computed(
  () => props.item.lang || props.item.path.split('.').at(-1).toLowerCase(),
)
const codeLines = ref(null)
const source = ref(false)
watch(
  () => props.item.focusLine,
  async (n) => {
    if (!n) return
    source.value = true
    await nextTick()
    const el = codeLines.value?.children[n - 1]
    if (el) el.scrollIntoView({ block: 'center' })
  },
  { immediate: true },
)
const running = ref(false)
const consent = ref(false)
const interactive = computed(
  () => lang.value === 'html' && props.item.source !== 'Preview',
)
watch(
  [() => props.item, source],
  () => {
    running.value = false
    consent.value = false
  },
  { flush: 'sync' },
)
function startDemo() {
  consent.value = false
  running.value = true
}
const demo = computed(
  () =>
    `<!doctype html><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; frame-src 'none'; worker-src 'none'"><meta name="referrer" content="no-referrer">` +
    props.item.text,
)
const table = computed(() =>
  lang.value === 'csv'
    ? Papa.parse(props.item.text, { preview: 101, skipEmptyLines: true }).data
    : null,
)
const pretty = computed(() => {
  if (lang.value === 'json')
    try {
      return JSON.stringify(JSON.parse(props.item.text), null, 2)
    } catch {}
  return props.item.text
})
const diagram = ref(''),
  diagramError = ref(''),
  metric = ref(1)
watch(
  () => props.item,
  async (item, _, cleanup) => {
    let cancelled = false
    cleanup(() => (cancelled = true))
    diagram.value = ''
    diagramError.value = ''
    if (lang.value !== 'mermaid') return
    try {
      if (item.text.length > 8000 || item.text.split('\n').length > 150)
        throw Error()
      const { renderMermaidSVG } = await import('beautiful-mermaid')
      if (!cancelled) diagram.value = renderMermaidSVG(item.text)
    } catch {
      if (!cancelled)
        diagramError.value = 'Unable to render this diagram. Showing source.'
    }
  },
  { immediate: true },
)
const chart = computed(() => {
  if (!table.value?.length) return []
  const rows = table.value
    .slice(1)
    .filter(
      (row) =>
        row[metric.value]?.trim() && Number.isFinite(Number(row[metric.value])),
    )
  const high = Math.max(
    1,
    ...rows.map((r) => Math.abs(Number(r[metric.value]))),
  )
  return rows.map((row) => ({
    label: row[0],
    value: row[metric.value],
    size: (100 * Math.abs(Number(row[metric.value]))) / high,
  }))
})
const page = computed(() => {
  if (diagram.value)
    return (
      '<meta http-equiv="Content-Security-Policy" content="default-src \'none\'; style-src \'unsafe-inline\'">' +
      DOMPurify.sanitize(diagram.value, {
        USE_PROFILES: { svg: true },
        FORBID_TAGS: ['a', 'foreignObject', 'use', 'animate', 'set'],
        FORBID_ATTR: ['href', 'xlink:href'],
      })
    )
  if (!['html', 'svg'].includes(lang.value)) return ''
  const clean = DOMPurify.sanitize(props.item.text, {
    USE_PROFILES: lang.value === 'svg' ? { svg: true } : { html: true },
    FORBID_TAGS: [
      'a',
      'form',
      'input',
      'button',
      'link',
      'meta',
      'base',
      'foreignObject',
      'animate',
      'set',
      'use',
    ],
    FORBID_ATTR: ['href', 'src', 'srcset', 'xlink:href'],
  })
  return (
    "<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'\">" +
    clean
  )
})
const code = computed(() => {
  const text = source.value ? props.item.text : pretty.value
  const fence = '`'.repeat(
    Math.max(3, ...(text.match(/`+/g) || []).map((m) => m.length + 1)),
  )
  const language =
    { js: 'javascript', py: 'python', sh: 'bash' }[lang.value] || lang.value
  return (
    fence +
    (/^[\w+-]+$/.test(language) ? language : '') +
    '\n' +
    text +
    '\n' +
    fence
  )
})
</script>
<template>
  <div class="artifact">
    <q-toggle dense label="Raw source" v-model="source" />
    <template v-if="interactive && !source">
      <q-btn
        dense
        flat
        no-caps
        v-if="!running"
        label="Run interactive preview"
        @click="consent = true"
      />
      <q-btn
        dense
        flat
        no-caps
        v-else
        label="Stop preview"
        @click="running = false"
      />
      <q-dialog v-model="consent">
        <q-card style="max-width: 420px"
          ><q-card-section>
            <strong>Run JavaScript from {{ item.path }}?</strong>
            <p>
              Review the source first. Only run code you trust. The frame cannot
              read your Synaxis page, but code can navigate its own frame or
              slow your browser. Keep private data out of the preview.
            </p> </q-card-section
          ><q-card-actions align="right">
            <q-btn flat no-caps label="Cancel" v-close-popup />
            <q-btn
              color="primary"
              no-caps
              label="Run once"
              @click="startDemo"
            /> </q-card-actions
        ></q-card>
      </q-dialog>
    </template>
    <small v-if="diagramError">{{ diagramError }}</small>
    <iframe
      v-if="interactive && running && !source"
      sandbox="allow-scripts"
      referrerpolicy="no-referrer"
      title="Interactive artifact preview"
      :srcdoc="demo"
    />
    <iframe
      v-else-if="!source && page"
      sandbox=""
      referrerpolicy="no-referrer"
      title="Static artifact preview"
      :srcdoc="page"
    />
    <div class="table" v-else-if="!source && table">
      <div v-if="chart.length">
        <div v-for="(row, i) in chart.slice(0, 16)" :key="i" class="bar">
          <span>{{ row.label }}</span>
          <div><div :style="{ width: row.size + '%' }" /></div>
          {{ row.value }}
        </div>
      </div>
      <small>Select a column heading to plot up to 16 values.</small>
      <table>
        <tr v-for="(row, i) in table" :key="i">
          <td v-for="(cell, j) in row.slice(0, 40)" :key="j">
            <button v-if="!i" @click="metric = j">{{ cell }}</button><template
              v-else
              >{{ cell }}</template
            >
          </td>
        </tr>
      </table>
      <small>Preview · up to 101 rows and 40 columns</small>
    </div>
    <MessageText
      v-else-if="!source && ['md', 'markdown'].includes(lang)"
      :text="item.text"
    />
    <pre
      ref="codeLines"
      v-else-if="source"
    ><span :class="{highlight:i+1===item.focusLine}" v-for="(line,i) in item.text.split('\n')" :key="i"><i>{{i+1}}</i>{{line+'\n'}}</span></pre>
    <MessageText v-else :text="code" />
  </div>
</template>
<style scoped>
.highlight {
  background: color-mix(in srgb, var(--hd-c-link) 20%, transparent);
}
.bar {
  display: grid;
  grid-template-columns: 25% 1fr auto;
  align-items: center;
  gap: 8px;
  font-size: 12px;
}
.bar span {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.bar div div {
  height: 7px;
  border-radius: 4px;
  background: var(--hd-c-link);
}
td button {
  border: 0;
  color: var(--hd-c-link);
  background: none;
  cursor: pointer;
}
.artifact {
  min-width: 0;
  overflow: auto;
}
iframe {
  width: 100%;
  border: 0;
  background: #fff;
  height: 48dvh;
  display: block;
  margin-top: 8px;
}
pre,
.table {
  overflow: auto;
  max-height: 55dvh;
  font-size: 13px;
}
i {
  display: inline-block;
  width: 5ch;
  color: var(--muted);
  user-select: none;
}
td {
  padding: 5px 10px;
  border: 1px solid var(--line);
  white-space: nowrap;
}
</style>
