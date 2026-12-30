<script setup>
import { computed, ref, watch, defineAsyncComponent } from 'vue'
import { chatMessages } from './chat.js'
import { runEvents } from './runEvents.js'
const MessageText = defineAsyncComponent(() => import('./MessageText.vue'))
const props = defineProps({
  oneShot: Boolean,
  hermesStream: Boolean,
  thread: Array,
  canContinue: Boolean,
  finished: Boolean,
  tool: String,
  output: String,
  turns: Array,
  disabled: Boolean,
})
const draft = defineModel()
const emit = defineEmits(['send'])
const feed = ref()
const following = ref(true)

const messages = computed(() => {
  if (props.oneShot && (props.tool !== 'Hermes' || props.hermesStream))
    return props.thread.flatMap((turn, index) => {
      const messages = []
      if (!index && turn.parent)
        messages.push({
          label: 'Earlier turns',
          text: 'Earlier output is no longer retained on this client.',
        })
      if (turn.prompt) messages.push({ mine: true, text: turn.prompt })
      messages.push(...runEvents(turn.raw, props.tool, turn.finished))
      return messages
    })
  return chatMessages(props.turns, props.output)
})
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
      <p v-if="!messages.length">
        {{
          finished
            ? 'No readable events. Check Terminal for raw output.'
            : 'Waiting for session output…'
        }}
      </p>
      <article
        v-for="(message, i) in messages"
        :key="i"
        :class="{ mine: message.mine }"
      >
        <details v-if="message.detail">
          <summary>{{ message.label }}</summary>
          <pre>{{ message.text }}</pre>
        </details>
        <template v-else>
          <b v-if="!message.mine">{{
            message.label || tool + ' · Session output'
          }}</b>
          <MessageText v-if="message.label === tool" :text="message.text" />
          <div v-else>{{ message.text }}</div>
        </template>
      </article>
    </div>
    <div class="composer" v-if="!oneShot || canContinue">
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
    <div v-if="oneShot" class="text-caption">
      {{
        canContinue
          ? 'Follow-ups reuse this profile and workspace. Prompts are passed as CLI arguments.'
          : finished
            ? 'This turn is closed.'
            : 'Waiting for the client to finish…'
      }}
      Terminal shows the selected turn only.
    </div>
    <div v-else class="text-caption q-mt-sm">
      Chat mirrors terminal output and may include echoed input. Use Terminal
      for interactive prompts.
    </div>
  </div>
</template>

<style scoped>
summary {
  cursor: pointer;
  font-weight: 600;
  color: var(--hd-c-link);
}
pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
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
