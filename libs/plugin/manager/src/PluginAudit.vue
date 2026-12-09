<script setup lang="ts">
/**
 * The Code audit tab of a plugin page: the result of the newest audit of the plugin's version, the
 * version and the commit it read, its day, the model that reviewed the code and the share of the code
 * it read, then its summary and, folded away, its findings and the earlier audits. A version no audit
 * is of says so and shows the newest audit of another version.
 */
import { computed } from 'vue'
import { formatAuditDate, getAuditView, getFindingPlace } from './audit'
import PluginAuditText from './PluginAuditText.vue'
import type { PluginAudit } from './plugins'
import { PLUGIN_WORDS as words } from './words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  audits: readonly PluginAudit[]
  version: string
}>()

/* --------------------------------- State ---------------------------------- */
const view = computed(() => getAuditView(props.audits, props.version))
const facts = computed(() => {
  const shown = view.value.shown
  if (!shown) return []
  const share = view.value.readShare
  return [
    words.auditOfVersion(shown.version),
    formatAuditDate(shown.auditedAt),
    shown.commit ? words.auditCommit(shown.commit) : '',
    shown.reviewer ? words.auditReviewer(shown.reviewer) : '',
    share === null ? '' : words.auditReadShare(share),
  ].filter((fact) => fact !== '')
})
</script>

<template>
  <p v-if="!view.shown" class="plugin-audit__none">{{ words.auditNone }}</p>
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
        <li
          v-for="(group, index) in view.findings"
          :key="index"
          class="plugin-audit__finding"
          :data-severity="group.severity"
        >
          <span class="plugin-audit__severity">{{ words.auditSeverity[group.severity] }}</span>
          <span class="plugin-audit__message">
            <PluginAuditText :text="group.message" />
            <span v-if="group.explanation" class="plugin-audit__explanation">
              <PluginAuditText :text="group.explanation" />
            </span>
          </span>
          <code v-if="group.file" class="plugin-audit__place" :title="group.file">
            {{ getFindingPlace(group) }}
          </code>
        </li>
      </ul>
    </details>
    <details v-if="view.earlier.length > 0" class="plugin-audit__fold">
      <summary>{{ words.auditEarlier(view.earlier.length) }}</summary>
      <ul class="plugin-audit__list">
        <li v-for="(record, index) in view.earlier" :key="index" class="plugin-audit__record">
          <span class="plugin-audit__version">{{ words.pluginVersion(record.version) }}</span>
          <strong class="plugin-audit__status" :data-status="record.status">
            {{ words.auditStatus[record.status] }}
          </strong>
          <time v-if="record.auditedAt" :datetime="record.auditedAt">
            {{ formatAuditDate(record.auditedAt) }}
          </time>
        </li>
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

.plugin-audit__fact,
.plugin-audit__version {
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

.plugin-audit__finding {
  display: grid;
  grid-template-columns: 4.5rem minmax(0, 1fr) auto;
  align-items: baseline;
  gap: 0.25rem 0.75rem;
}

.plugin-audit__severity {
  color: var(--numen-hushed);
  font-size: var(--numen-text-1);
  font-weight: 500;
}

.plugin-audit__finding[data-severity='critical'] .plugin-audit__severity {
  color: var(--numen-alarm);
}

.plugin-audit__finding[data-severity='warning'] .plugin-audit__severity {
  color: var(--numen-caution-fg);
}

.plugin-audit__message {
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
  min-inline-size: 0;
  overflow-wrap: anywhere;
}

.plugin-audit__explanation {
  color: var(--numen-hushed);
  font-size: var(--numen-text-1);
}

.plugin-audit__place {
  color: var(--numen-hushed);
  font-family: var(--numen-font-mono);
  font-size: var(--numen-text-1);
  overflow-wrap: anywhere;
}

.plugin-audit__record {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0.25rem 0.75rem;
}

.plugin-audit__record time {
  color: var(--numen-hushed);
  font-size: var(--numen-text-1);
}

@container settings (max-width: 34rem) {
  .plugin-audit__finding {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
