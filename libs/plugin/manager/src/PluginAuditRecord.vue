<script setup lang="ts">
/** The audit of an earlier version as a row: its version, its day and commit under it, and its result at the right. */
import { getAuditRecordNote } from './audit'
import type { PluginAudit } from './plugins'
import { t } from './t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  audit: PluginAudit
}>()
</script>

<template>
  <li class="plugin-audit-record">
    <span class="plugin-audit-record__label">
      <span class="plugin-audit-record__text">
        {{ t('plugin.version', { version: props.audit.version }) }}
      </span>
      <span class="plugin-audit-record__note">{{ getAuditRecordNote(props.audit) }}</span>
    </span>
    <strong class="plugin-audit-status" :data-status="props.audit.status">
      {{ t(`audit.status.${props.audit.status}`) }}
    </strong>
  </li>
</template>

<style scoped>
.plugin-audit-record {
  display: flex;
  align-items: center;
  gap: var(--numen-panel-gap);
  box-sizing: border-box;
  min-block-size: var(--settings-row-min);
  padding-block: var(--settings-row-pad);
  border-block-end: var(--numen-stroke) solid var(--numen-rule);
}

.plugin-audit-record:last-child {
  border-block-end: none;
}

.plugin-audit-record__label {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-inline-size: 0;
}

.plugin-audit-record__text {
  color: var(--numen-ink);
  overflow-wrap: anywhere;
}

.plugin-audit-record__note {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  font-variant-numeric: tabular-nums;
}
</style>
