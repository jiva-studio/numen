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
    <IslandCard :title="words.auditLatest" data-testid="audit-latest">
      <template #aside>
        <strong class="plugin-audit-status" :data-status="view.shown.status">
          {{ words.auditStatus[view.shown.status] }}
        </strong>
      </template>
      <dl class="plugin-audit__facts">
        <div v-for="fact in facts" :key="fact.label" class="plugin-audit__row">
          <dt class="plugin-audit__label">{{ fact.label }}</dt>
          <dd class="plugin-audit__value">
            <code v-if="fact.isCode" class="plugin-audit__code">{{ fact.value }}</code>
            <template v-else>{{ fact.value }}</template>
          </dd>
        </div>
      </dl>
    </IslandCard>
    <IslandCard v-if="view.shown.summary" :title="words.auditSummary" data-testid="audit-summary">
      <p class="plugin-audit__summary">
        <PluginAuditText :text="view.shown.summary" />
      </p>
    </IslandCard>
    <IslandCard
      v-if="view.findings.length > 0"
      :title="words.auditFindings"
      data-testid="audit-findings"
    >
      <template #aside>{{ view.findings.length }}</template>
      <ul class="plugin-audit__list">
        <PluginAuditFinding v-for="(group, index) in view.findings" :key="index" :group="group" />
      </ul>
    </IslandCard>
    <IslandCard
      v-if="view.earlier.length > 0"
      :title="words.auditEarlier"
      data-testid="audit-earlier"
    >
      <template #aside>{{ view.earlier.length }}</template>
      <ul class="plugin-audit__list">
        <PluginAuditRecord
          v-for="audit in view.earlier"
          :key="`${audit.version}-${audit.auditedAt}`"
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

.plugin-audit__facts,
.plugin-audit__list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.plugin-audit__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--numen-panel-gap);
  box-sizing: border-box;
  min-block-size: var(--settings-row-min);
  padding-block: var(--settings-row-pad);
  border-block-end: var(--numen-stroke) solid var(--numen-rule);
}

.plugin-audit__row:last-child {
  border-block-end: none;
}

.plugin-audit__label {
  color: var(--numen-ink);
  font-weight: 500;
}

.plugin-audit__value {
  margin: 0;
  min-inline-size: 0;
  color: var(--numen-hushed);
  font-variant-numeric: tabular-nums;
  text-align: end;
  overflow-wrap: anywhere;
}

.plugin-audit__code {
  font-family: var(--numen-font-mono);
  font-size: var(--numen-text-1);
}

.plugin-audit__summary {
  margin: 0;
  padding-block: var(--settings-row-pad);
  color: var(--numen-ink);
}
</style>
