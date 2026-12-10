<script setup lang="ts">
/** One group of findings of a code audit: its severity, what was found and why, and where. */
import { getFindingPlace, type PluginAuditFindingGroup } from './audit'
import PluginAuditText from './PluginAuditText.vue'
import { PLUGIN_WORDS as words } from './words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  group: PluginAuditFindingGroup
}>()
</script>

<template>
  <li class="plugin-audit-finding" :data-severity="props.group.severity">
    <span class="plugin-audit-finding__severity">
      {{ words.auditSeverity[props.group.severity] }}
    </span>
    <span class="plugin-audit-finding__message">
      <PluginAuditText :text="props.group.message" />
      <span v-if="props.group.explanation" class="plugin-audit-finding__explanation">
        <PluginAuditText :text="props.group.explanation" />
      </span>
    </span>
    <code v-if="props.group.file" class="plugin-audit-finding__place">
      {{ getFindingPlace(props.group) }}
    </code>
  </li>
</template>

<style scoped>
.plugin-audit-finding {
  display: grid;
  grid-template-columns: 4.5rem minmax(0, 1fr) auto;
  align-items: baseline;
  gap: 0.25rem 0.75rem;
}

.plugin-audit-finding__severity {
  color: var(--numen-hushed);
  font-size: var(--numen-text-1);
  font-weight: 500;
}

.plugin-audit-finding[data-severity='critical'] .plugin-audit-finding__severity {
  color: var(--numen-alarm);
}

.plugin-audit-finding[data-severity='warning'] .plugin-audit-finding__severity {
  color: var(--numen-caution-fg);
}

.plugin-audit-finding__message {
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
  min-inline-size: 0;
  overflow-wrap: anywhere;
}

.plugin-audit-finding__explanation {
  color: var(--numen-hushed);
  font-size: var(--numen-text-1);
}

.plugin-audit-finding__place {
  color: var(--numen-hushed);
  font-family: var(--numen-font-mono);
  font-size: var(--numen-text-1);
  overflow-wrap: anywhere;
}

@container settings (max-width: 34rem) {
  .plugin-audit-finding {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
