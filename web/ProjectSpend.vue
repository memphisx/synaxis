<script setup>
defineProps({ total: Object, error: String })
</script>
<template>
  <div
    v-if="total && (total.linked || total.budget || total.omitted)"
    class="spend"
    aria-label="Project spending"
    role="group"
  >
    <strong>Project spending</strong>
    <p v-if="error" role="status">{{ error }}</p>
    <template v-else>
      <div v-if="total.priced">
        <b
          v-if="total.warning"
          role="status"
          :class="{ 'text-negative': total.percent >= 100 }"
          >{{ total.warning }} ·
        </b>
        ${{ total.spend.toFixed(4) }} USD
        <template v-if="total.percent !== null">
          · {{ total.percent }}% of ${{ total.budget }} target</template
        >
        <progress
          v-if="total.budget"
          aria-label="Project budget used"
          :max="total.budget"
          :value="Math.min(total.spend, total.budget)"
        />
        <p v-if="total.estimates">
          Includes ${{ total.estimated.toFixed(4) }} estimated across
          {{ total.estimates }} runs.
        </p>
      </div>
      <p v-else>
        {{
          total.linked
            ? 'No prices available for linked runs.'
            : 'No linked runs yet.'
        }}
      </p>
      <p>
        {{ total.priced }} of {{ total.linked }} linked runs priced<span
          v-if="total.omitted"
        >
          · {{ total.omitted }} older attempts omitted</span
        >
      </p>
      <p v-if="total.budget">
        Based on retained workflow history.
        <template v-if="total.enforced"
          >New approvals, claims and launches are blocked at the target. Missing
          prices are excluded.</template
        ><template v-else>This target does not stop launches.</template>
      </p>
    </template>
  </div>
</template>
<style scoped>
.spend {
  padding: 14px;
  margin: 12px 0;
  background: var(--hd-c-pressed);
  border-radius: 12px;
  overflow-wrap: anywhere;
}
.spend p {
  font-size: 13px;
  margin: 4px 0 0;
}
progress {
  display: block;
  width: 100%;
  accent-color: var(--hd-c-link);
  margin-block: 6px;
}
</style>
