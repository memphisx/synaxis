<script setup>
import { computed, ref, watch } from 'vue'
import { chatMessages } from './chat.js'
const props = defineProps({
  tool: String,
  output: String,
  turns: Array,
  disabled: Boolean,
})
const draft = defineModel()
const emit = defineEmits(['send'])
const feed = ref()
const following = ref(true)

const messages = computed(() => chatMessages(props.turns, props.output))
function track() {
  const el = feed.value
  following.value = el.scrollHeight - el.scrollTop - el.clientHeight < 40
}
watch(
  [messages, feed],
  () => {
    if (feed.value && following.value)
      feed.value.scrollTop = feed.value.scrollHeight
  },
  { flush: 'post' },
)
function enter(event) {
  if (event.isComposing) return
  event.preventDefault()
  if (!props.disabled && !event.repeat) emit('send')
}
</script>

<template>
  <div class="conversation">
    <div
      class="feed"
      ref="feed"
      @scroll="track"
      tabindex="0"
      aria-label="Session output"
    >
      <p v-if="!messages.length">Waiting for session output…</p>
      <article
        v-for="(message, i) in messages"
        :key="i"
        :class="{ mine: message.mine }"
      >
        <b v-if="!message.mine">{{ tool }} · Session output</b>
        <div>{{ message.text }}</div>
      </article>
    </div>
    <div class="composer">
      <textarea
        v-model="draft"
        rows="2"
        :placeholder="'Message ' + tool + '…'"
        :disabled="disabled"
        aria-label="Message the session"
        @keydown.enter.exact="enter"
      />
      <q-btn
        color="primary"
        no-caps
        rounded
        label="Send"
        :disable="disabled || !draft.trim()"
        @click="emit('send')"
      />
    </div>
    <div class="text-caption q-mt-sm">
      Chat mirrors terminal output and may include echoed input. Use Terminal
      for interactive prompts.
    </div>
  </div>
</template>

<style scoped>
.conversation {
  max-width: 740px;
  margin: 16px auto 0;
}
.feed {
  height: clamp(250px, 48dvh, 540px);
  overflow: auto;
  padding: 12px;
  overflow-anchor: none;
}
article {
  margin-bottom: 22px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 15px;
  line-height: 1.6;
}
article b {
  display: block;
  color: var(--hd-c-link);
  margin-bottom: 6px;
  font-size: 13px;
}
.mine {
  margin-left: auto;
  max-width: 86%;
  width: fit-content;
  background: var(--hd-c-pressed);
  border-radius: 18px 18px 4px 18px;
  padding: 12px 18px;
}
.composer {
  display: flex;
  align-items: end;
  gap: 10px;
  border: 1px solid var(--hd-c-divider);
  border-radius: 18px;
  padding: 12px;
}
.composer:focus-within {
  border-color: var(--hd-c-link);
}
textarea {
  flex: 1;
  min-width: 0;
  border: none;
  outline: none;
  background: none;
  color: inherit;
  font: inherit;
  font-size: 16px;
  resize: vertical;
}
</style>
