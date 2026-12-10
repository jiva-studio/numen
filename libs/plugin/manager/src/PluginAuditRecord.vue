<script setup lang="ts">
/** One earlier code audit: its version, its result and its day. */
import { formatAuditDate } from './audit'
import type { PluginAudit } from './plugins'
import { PLUGIN_WORDS as words } from './words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  audit: PluginAudit
}>()
</script>

<template>
  <li class="plugin-audit-record">
    <span class="plugin-audit-record__version">{{ words.pluginVersion(props.audit.version) }}</span>
    <strong class="plugin-audit-record__status" :data-status="props.audit.status">
      {{ words.auditStatus[props.audit.status] }}
    </strong>
    <time v-if="props.audit.auditedAt" :datetime="props.audit.auditedAt">
      {{ formatAuditDate(props.audit.auditedAt) }}
    </time>
  </li>
</template>

<style scoped>
.plugin-audit-record {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0.25rem 0.75rem;
}

.plugin-audit-record__version,
.plugin-audit-record time {
  color: var(--numen-hushed);
  font-size: var(--numen-text-1);
  font-variant-numeric: tabular-nums;
}

.plugin-audit-record__status {
  font-weight: 600;
}

.plugin-audit-record__status[data-status='pass'] {
  color: var(--numen-positive);
}

.plugin-audit-record__status[data-status='warn'] {
  color: var(--numen-caution-fg);
}

.plugin-audit-record__status[data-status='fail'] {
  color: var(--numen-alarm);
}
</style>
