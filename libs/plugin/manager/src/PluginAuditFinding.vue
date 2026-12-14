<script setup lang="ts">
/** One group of findings of a code audit as a row: an icon of its severity, what was found, and why under it. */
import { Info, OctagonAlert, TriangleAlert } from '@lucide/vue'
import type { Component } from 'vue'
import type { PluginAuditFindingGroup } from './audit'
import PluginAuditText from './PluginAuditText.vue'
import type { PluginAuditSeverity } from './plugins'
import { PLUGIN_WORDS as words } from './words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  group: PluginAuditFindingGroup
}>()

/* -------------------------------- Helpers --------------------------------- */
const SEVERITY_ICONS: Readonly<Record<PluginAuditSeverity, Component>> = {
  critical: OctagonAlert,
  warning: TriangleAlert,
  info: Info,
}
</script>

<template>
  <li class="plugin-audit-finding" :data-severity="props.group.severity">
    <span
      class="plugin-audit-finding__icon"
      role="img"
      :aria-label="words.auditSeverity[props.group.severity]"
    >
      <component :is="SEVERITY_ICONS[props.group.severity]" :size="16" aria-hidden="true" />
    </span>
    <span class="plugin-audit-finding__label">
      <span class="plugin-audit-finding__text">
        <PluginAuditText :text="props.group.message" />
      </span>
      <span v-if="props.group.explanation" class="plugin-audit-finding__note">
        <PluginAuditText :text="props.group.explanation" />
      </span>
    </span>
  </li>
</template>

<style scoped>
.plugin-audit-finding {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  box-sizing: border-box;
  min-block-size: var(--settings-row-min);
  padding-block: var(--settings-row-pad);
  border-block-end: var(--numen-stroke) solid var(--numen-rule);
}

.plugin-audit-finding:last-child {
  border-block-end: none;
}

.plugin-audit-finding__icon {
  display: inline-flex;
  flex: none;
  color: var(--numen-hushed);
}

.plugin-audit-finding[data-severity='critical'] .plugin-audit-finding__icon {
  color: var(--numen-alarm);
}

.plugin-audit-finding[data-severity='warning'] .plugin-audit-finding__icon {
  color: var(--numen-caution-fg);
}

.plugin-audit-finding__label {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-inline-size: 0;
}

.plugin-audit-finding__text {
  color: var(--numen-ink);
  overflow-wrap: anywhere;
}

.plugin-audit-finding__note {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  overflow-wrap: anywhere;
}
</style>
