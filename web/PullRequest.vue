<script setup>
import { computed, ref } from 'vue'
import { copyText } from './copy.js'
import { githubProject, reviewLinks } from './pullRequest.js'
const props = defineProps({ task: Object, repository: String })
const base = ref('main')
const links = computed(() =>
  reviewLinks(props.repository, base.value, props.task.Handoff),
)
const draft = ref(
  [
    props.task.Workflow.Name,
    '',
    props.task.Result,
    '',
    'Reviewed commit: ' + props.task.Handoff.Head,
  ].join('\n'),
)
</script>
<template>
  <details v-if="githubProject(repository)">
    <summary>Prepare pull request</summary>
    <p>
      Confirm the commit and branch are available on
      {{ githubProject(repository) }}. A branch may have moved since
      publication. Check the revision before submitting.
    </p>
    <q-input
      label="Base branch"
      dense
      outlined
      v-model="base"
      maxlength="200"
      :error="!links"
      error-message="Choose a valid branch name."
    />
    <template v-if="links">
      <p>
        <a :href="links.commit" target="_blank" rel="noopener noreferrer"
          >Compare published commit on GitHub</a
        >
      </p>
      <q-input
        v-model="draft"
        type="textarea"
        outlined
        label="Review title and description"
      />
      <p>
        Remove private details before copying. The draft stays in this browser.
      </p>
      <q-btn
        flat
        no-caps
        label="Copy draft"
        :disable="!draft.trim()"
        @click="copyText(draft)"
      />
      <p v-if="links.proposal">
        <a :href="links.proposal" target="_blank" rel="noopener noreferrer"
          >Open pull request form for {{ task.Handoff.Branch }}</a
        >
      </p>
      <p v-else>Publish a different source branch to open a pull request.</p>
    </template>
  </details>
</template>
<style scoped>
details {
  margin-block: 10px;
  overflow-wrap: anywhere;
}
summary,
a {
  color: var(--hd-c-link);
  cursor: pointer;
}
</style>
