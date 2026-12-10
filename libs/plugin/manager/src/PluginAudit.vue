<script setup lang="ts">
/**
 * The Code audit tab of a plugin page: the result of the newest audit of the plugin's version, the
 * version and the commit it read, its day, the model that reviewed the code and the share of the code
 * it read, then its summary and, folded away, its findings and the earlier audits. A version no audit
 * is of says so and shows the newest audit of another version. Audits that could not be read say so.
 */
import { computed } from 'vue'
import { getAuditFacts, getAuditView } from './audit'
import PluginAuditFinding from './PluginAuditFinding.vue'
import PluginAuditRecord from './PluginAuditRecord.vue'
import PluginAuditText from './PluginAuditText.vue'
import type { PluginAudit } from './plugins'
import { PLUGIN_WORDS as words } from './words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  audits: readonly PluginAudit[]
  version: string
  isUnavailable?: boolean
}>()

/* --------------------------------- State ---------------------------------- */
const view = computed(() => getAuditView(props.audits, props.version))
const facts = computed(() => getAuditFacts(view.value))
</script>

<template>
  <p v-if="props.isUnavailable" class="plugin-audit__none">{{ words.auditUnavailable }}</p>
  <p v-else-if="!view.shown" class="plugin-audit__none">{{ words.auditNone }}</p>
  <div v-else class="settings-card plugin-audit">
    <p v-if="view.isOtherVersion" class="plugin-audit__other">
      {{ words.auditOtherVersion(props.version, view.shown.version) }}
    </p>
    <p class="plugin-audit__result">
      <strong class="plugin-audit__status" :data-status="view.shown.status">
        {{ words.auditStatus[view.shown.status] }}
      </strong>
      <span v-for="fact in facts" :key="fact" class="plugin-audit__fact">{{ fact }}</span>
    </p>
    <p v-if="view.shown.summary" class="plugin-audit__summary">
      <PluginAuditText :text="view.shown.summary" />
    </p>
    <details v-if="view.findings.length > 0" class="plugin-audit__fold">
      <summary>{{ words.auditFindings(view.findings.length) }}</summary>
      <ul class="plugin-audit__list">
        <PluginAuditFinding v-for="(group, index) in view.findings" :key="index" :group="group" />
      </ul>
    </details>
    <details v-if="view.earlier.length > 0" class="plugin-audit__fold">
      <summary>{{ words.auditEarlier(view.earlier.length) }}</summary>
      <ul class="plugin-audit__list">
        <PluginAuditRecord v-for="(audit, index) in view.earlier" :key="index" :audit="audit" />
      </ul>
    </details>
  </div>
</template>

<style scoped>
.plugin-audit {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  margin: 0;
}

.plugin-audit__none {
  margin: 0;
  padding-inline: var(--settings-card-pad);
  color: var(--numen-hushed);
}

.plugin-audit__other {
  margin: 0;
  color: var(--numen-caution-fg);
}

.plugin-audit__result {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0.25rem 0.75rem;
  margin: 0;
}

.plugin-audit__fact {
  color: var(--numen-hushed);
  font-size: var(--numen-text-1);
  font-variant-numeric: tabular-nums;
}

.plugin-audit__status {
  font-weight: 600;
}

.plugin-audit__status[data-status='pass'] {
  color: var(--numen-positive);
}

.plugin-audit__status[data-status='warn'] {
  color: var(--numen-caution-fg);
}

.plugin-audit__status[data-status='fail'] {
  color: var(--numen-alarm);
}

.plugin-audit__summary {
  margin: 0;
  color: var(--numen-ink);
  max-inline-size: 48rem;
}

.plugin-audit__fold > summary {
  color: var(--numen-ink);
  cursor: pointer;
}

.plugin-audit__list {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  margin: var(--settings-near) 0 0;
  padding: 0;
  list-style: none;
}
</style>
