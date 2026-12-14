<script setup lang="ts">
/**
 * The Code audit tab of a plugin page, in groups: the newest audit of the plugin's version with its
 * result in the header and its version, day, commit, reviewing model and share of the code read as
 * rows; its summary; its findings; and the audits of earlier versions. A version no audit is of says
 * so in the first row of the latest audit, which is then the newest audit of another version. No
 * audit, and audits that could not be read, say so in the body of the latest audit.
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
const shown = computed(() => (props.isUnavailable ? null : view.value.shown))
</script>

<template>
  <IslandCard :title="words.auditLatest">
    <template v-if="shown" #aside>
      <strong class="plugin-audit-status" :data-status="shown.status">
        {{ words.auditStatus[shown.status] }}
      </strong>
    </template>
    <p v-if="props.isUnavailable" class="plugin-audit__row">{{ words.auditUnavailable }}</p>
    <p v-else-if="!shown" class="plugin-audit__row">{{ words.auditNone }}</p>
    <template v-else>
      <p v-if="view.isOtherVersion" class="plugin-audit__row plugin-audit__row--other">
        {{ words.auditOtherVersion(props.version, shown.version) }}
      </p>
      <PluginAuditFacts :facts="facts" />
    </template>
  </IslandCard>
  <template v-if="shown">
    <IslandCard v-if="shown.summary" :title="words.auditSummary">
      <p class="plugin-audit__summary">
        <PluginAuditText :text="shown.summary" />
      </p>
    </IslandCard>
    <IslandCard v-if="view.findings.length > 0" :title="words.auditFindings">
      <ul class="plugin-audit__list">
        <PluginAuditFinding v-for="(group, index) in view.findings" :key="index" :group="group" />
      </ul>
    </IslandCard>
    <IslandCard v-if="view.earlier.length > 0" :title="words.auditEarlier">
      <ul class="plugin-audit__list">
        <PluginAuditRecord v-for="audit in view.earlier" :key="audit.version" :audit="audit" />
      </ul>
    </IslandCard>
  </template>
</template>

<style scoped>
.plugin-audit__row {
  display: flex;
  align-items: center;
  box-sizing: border-box;
  min-block-size: var(--settings-row-min);
  margin: 0;
  padding-block: var(--settings-row-pad);
  color: var(--numen-hushed);
}

.plugin-audit__row--other {
  border-block-end: var(--numen-stroke) solid var(--numen-rule);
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
