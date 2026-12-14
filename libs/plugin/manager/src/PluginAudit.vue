<script setup lang="ts">
/**
 * The Code audit tab of a plugin page, in groups: the newest audit of the plugin's version with its
 * result in the header and its version, day, commit, reviewing model and share of the code read as
 * rows; its summary; its findings; and the audits of earlier versions. A version no audit is of says
 * so and shows the newest audit of another version. Audits that could not be read say so.
 */
import { IslandCard } from '@numen/ui'
import { computed } from 'vue'
import { getAuditFacts, getAuditView } from './audit'
import PluginAuditFacts from './PluginAuditFacts.vue'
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
  <template v-else>
    <p v-if="view.isOtherVersion" class="plugin-audit__other">
      {{ words.auditOtherVersion(props.version, view.shown.version) }}
    </p>
    <IslandCard :title="words.auditLatest">
      <template #aside>
        <strong class="plugin-audit-status" :data-status="view.shown.status">
          {{ words.auditStatus[view.shown.status] }}
        </strong>
      </template>
      <PluginAuditFacts :facts="facts" />
    </IslandCard>
    <IslandCard v-if="view.shown.summary" :title="words.auditSummary">
      <p class="plugin-audit__summary">
        <PluginAuditText :text="view.shown.summary" />
      </p>
    </IslandCard>
    <IslandCard
      v-if="view.findings.length > 0"
      :title="words.auditFindings"
     
    >
      <template #aside>{{ view.findings.length }}</template>
      <ul class="plugin-audit__list">
        <PluginAuditFinding v-for="(group, index) in view.findings" :key="index" :group="group" />
      </ul>
    </IslandCard>
    <IslandCard
      v-if="view.earlier.length > 0"
      :title="words.auditEarlier"
     
    >
      <template #aside>{{ view.earlier.length }}</template>
      <ul class="plugin-audit__list">
        <PluginAuditRecord
          v-for="audit in view.earlier"
          :key="audit.version"
          :audit="audit"
        />
      </ul>
    </IslandCard>
  </template>
</template>

<style scoped>
.plugin-audit__none {
  margin: 0;
  padding-inline: var(--settings-card-pad);
  color: var(--numen-hushed);
}

.plugin-audit__other {
  margin: 0;
  padding-inline: var(--settings-card-pad);
  color: var(--numen-caution-fg);
}

.plugin-audit__list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.plugin-audit__summary {
  margin: 0;
  padding-block: var(--settings-row-pad);
  color: var(--numen-ink);
}
</style>
