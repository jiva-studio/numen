<script setup lang="ts">
/** The audit of an earlier version as a row: its day, its version, its commit, its result and how much it found. */
import { formatAuditCommit, formatAuditDate } from './audit'
import type { PluginAudit } from './plugins'
import { PLUGIN_WORDS as words } from './words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  audit: PluginAudit
}>()
</script>

<template>
  <li class="plugin-audit-record">
    <time class="plugin-audit-record__day" :datetime="props.audit.auditedAt || undefined">
      {{ formatAuditDate(props.audit.auditedAt) }}
    </time>
    <span class="plugin-audit-record__version">{{ words.pluginVersion(props.audit.version) }}</span>
    <code class="plugin-audit-record__commit">{{ formatAuditCommit(props.audit.commit) }}</code>
    <span class="plugin-audit-record__result">
      <strong class="plugin-audit-status" :data-status="props.audit.status">
        {{ words.auditStatus[props.audit.status] }}
      </strong>
      <span class="plugin-audit-record__count">
        {{ words.auditFindingCount(props.audit.findings.length) }}
      </span>
    </span>
  </li>
</template>

<style scoped>
.plugin-audit-record {
  display: grid;
  grid-template-columns: 7rem minmax(0, 1fr) auto auto;
  align-items: baseline;
  gap: 0.25rem 1rem;
  box-sizing: border-box;
  min-block-size: var(--settings-row-min);
  padding-block: var(--settings-row-pad);
  border-block-end: var(--numen-stroke) solid var(--numen-rule);
  font-variant-numeric: tabular-nums;
}

.plugin-audit-record:last-child {
  border-block-end: none;
}

.plugin-audit-record__day,
.plugin-audit-record__count {
  color: var(--numen-hushed);
}

.plugin-audit-record__version {
  color: var(--numen-ink);
  font-weight: 500;
  overflow-wrap: anywhere;
}

.plugin-audit-record__commit {
  color: var(--numen-hushed);
  font-family: var(--numen-font-mono);
  font-size: var(--numen-text-1);
}

.plugin-audit-record__result {
  display: flex;
  align-items: baseline;
  justify-content: flex-end;
  gap: 0.5rem;
}

@container settings (max-width: 34rem) {
  .plugin-audit-record {
    grid-template-columns: minmax(0, 1fr) auto;
  }
}
</style>
