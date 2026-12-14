<script setup lang="ts">
/** The facts of a code audit as rows: what each is on the left, its value on the right. */
import type { PluginAuditFact } from './audit'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  facts: readonly PluginAuditFact[]
}>()
</script>

<template>
  <dl class="plugin-audit-facts">
    <div v-for="fact in props.facts" :key="fact.label" class="plugin-audit-facts__row">
      <dt class="plugin-audit-facts__label">{{ fact.label }}</dt>
      <dd class="plugin-audit-facts__value">
        <code v-if="fact.isCode" class="plugin-audit-facts__code">{{ fact.value }}</code>
        <template v-else>{{ fact.value }}</template>
      </dd>
    </div>
  </dl>
</template>

<style scoped>
.plugin-audit-facts {
  margin: 0;
}

.plugin-audit-facts__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--numen-panel-gap);
  box-sizing: border-box;
  min-block-size: var(--settings-row-min);
  padding-block: var(--settings-row-pad);
  border-block-end: var(--numen-stroke) solid var(--numen-rule);
}

.plugin-audit-facts__row:last-child {
  border-block-end: none;
}

.plugin-audit-facts__label {
  color: var(--numen-ink);
  font-weight: 500;
}

.plugin-audit-facts__value {
  margin: 0;
  min-inline-size: 0;
  color: var(--numen-hushed);
  font-variant-numeric: tabular-nums;
  text-align: end;
  overflow-wrap: anywhere;
}

.plugin-audit-facts__code {
  font-family: var(--numen-font-mono);
  font-size: var(--numen-text-1);
}
</style>
