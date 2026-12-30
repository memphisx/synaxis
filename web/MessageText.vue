<script setup>
import { copyText } from './copy.js'
import { computed } from 'vue'
import { Marked } from 'marked'
import DOMPurify from 'dompurify'
import hljs from 'highlight.js/lib/core'
import javascript from 'highlight.js/lib/languages/javascript'
import python from 'highlight.js/lib/languages/python'
import go from 'highlight.js/lib/languages/go'
import diff from 'highlight.js/lib/languages/diff'
import bash from 'highlight.js/lib/languages/bash'
import json from 'highlight.js/lib/languages/json'
const props = defineProps({ text: String })
for (const [name, language] of Object.entries({
  javascript,
  python,
  go,
  diff,
  bash,
  json,
}))
  hljs.registerLanguage(name, language)
const markdown = new Marked({
  renderer: {
    html() {
      return ''
    },
    image() {
      return ''
    },
    code({ text, lang }) {
      const language = lang?.split(/\s/)[0]
      if (!language || !hljs.getLanguage(language)) return false
      return (
        '<pre><code>' +
        hljs.highlight(text, { language, ignoreIllegals: true }).value +
        '</code></pre>'
      )
    },
  },
})
const html = computed(() =>
  DOMPurify.sanitize(markdown.parse(props.text), {
    ALLOWED_TAGS: [
      'p',
      'h1',
      'h2',
      'h3',
      'h4',
      'strong',
      'em',
      'blockquote',
      'br',
      'code',
      'pre',
      'span',
      'ul',
      'ol',
      'li',
      'del',
      'table',
      'thead',
      'tbody',
      'td',
      'th',
      'tr',
      'hr',
    ],
    ALLOWED_ATTR: ['class'],
    ALLOW_DATA_ATTR: false,
  }),
)
// Attach controls after sanitization so generated markup cannot supply actions.
function addCopyButtons(el) {
  for (const pre of el.querySelectorAll('pre')) {
    if (pre.querySelector('button')) continue
    const text = pre.textContent
    const button = document.createElement('button')
    button.type = 'button'
    button.textContent = 'Copy code'
    button.onclick = () => copyText(text)
    pre.prepend(button)
  }
}
const vCodeCopy = { mounted: addCopyButtons, updated: addCopyButtons }
</script>
<template><div class="message" v-code-copy v-html="html"></div></template>
<style scoped>
.message {
  white-space: normal;
}
.message :deep(pre) {
  background: #101923;
  color: #deebfa;
  border-radius: 12px;
  padding: 14px;
  overflow: auto;
  white-space: pre;
}
.message :deep(pre button) {
  color: #deebfa;
  background: #223344;
  border: 1px solid #506478;
  padding: 3px 8px;
  border-radius: 6px;
  cursor: pointer;
  display: block;
  margin: 0 0 10px auto;
  font: inherit;
  font-size: 12px;
}
.message :deep(code) {
  font-size: 14px;
}
.message :deep(.hljs-addition),
.message :deep(.hljs-string) {
  color: #83e2ac;
}
.message :deep(.hljs-deletion) {
  color: #ffabab;
}
.message :deep(.hljs-keyword),
.message :deep(.hljs-number) {
  color: #8ecfff;
}
.message :deep(.hljs-comment) {
  color: #b6bec9;
}
.message :deep(:is(h1, h2, h3, h4)) {
  font: 600 18px/1.5 var(--hd-font-family-base);
  letter-spacing: normal;
  margin-block: 12px;
}
.message :deep(table) {
  display: block;
  overflow: auto;
}
.message :deep(td),
.message :deep(th) {
  padding: 6px;
  border: 1px solid var(--hd-c-divider);
}
</style>
