import { ref, shallowRef, watch } from 'vue'

// Only keep restored content for the open conversation. Never put responses
// in localStorage, shared node snapshots or the service worker's cache.
export function useChatHistory(source, api) {
  const turns = shallowRef(new Map()),
    state = ref(''),
    retry = ref(0)
  watch(
    [source, retry],
    async ([selection], _, cleanup) => {
      let cancelled = false
      cleanup(() => {
        cancelled = true
      })
      turns.value = new Map()
      state.value = ''
      if (!selection) return
      const [node, first] = JSON.parse(selection)
      let id = first
      const loaded = new Map()
      state.value = 'loading'
      try {
        while (id && !cancelled && !loaded.has(id)) {
          const parts = []
          let parent, prompt
          for (let index = 0; !cancelled; index++) {
            const request = Array.from(
              crypto.getRandomValues(new Uint8Array(16)),
              (v) => v.toString(16).padStart(2, '0'),
            ).join('')
            const cmd = {
              Action: 'chat-page',
              Node: node,
              ID: id,
              RequestID: request,
              Input: String(index),
            }
            await api(cmd)
            let page
            for (let i = 0; i < 30 && !cancelled; i++) {
              await new Promise((resolve) =>
                setTimeout(resolve, i < 3 ? 100 : 300),
              )
              if (cancelled) return
              const raw = await api({ ...cmd, Operation: 'poll' })
              if (raw) {
                page = JSON.parse(raw)
                break
              }
            }
            if (cancelled) return
            if (
              !page ||
              page.Request !== request ||
              page.Index !== index ||
              page.ID !== id
            )
              throw Error()
            if (page.Missing) {
              state.value = 'missing'
              return
            }
            if (index === 0) {
              parent = page.Parent
              prompt = page.Prompt
            }
            parts.push(atob(page.Data || ''))
            if (page.Last) break
          }
          if (cancelled) return
          loaded.set(id, {
            id,
            parent,
            prompt,
            raw: parts.join(''),
            finished: true,
          })
          turns.value = new Map(loaded)
          id = parent
        }
        if (!cancelled) state.value = ''
      } catch {
        if (!cancelled) state.value = 'retry'
      }
    },
    { immediate: true },
  )
  return { turns, state, reload: () => retry.value++ }
}
