<script setup lang="ts">
/**
 * One version of a plugin in its Version history: the version, marked where it is the installed one,
 * and its day in the header; its first three changes, the rest behind a button, or the notes its
 * author wrote; then, only where the version has a code audit, the day, the commit and the result
 * of it.
 */
import { computed, ref } from 'vue'
import { IslandCard, Prose } from '@numen/ui'
import { formatAuditDate } from './audit'
import type { PluginAudit } from './plugins'
import type { PluginRelease } from './report'
import { PLUGIN_WORDS as words } from './words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  release: PluginRelease
  audit: PluginAudit | null
  isInstalled: boolean
}>()

/* --------------------------------- State ---------------------------------- */
const SHOWN_CHANGES = 3
const isExpanded = ref(false)
const hiddenCount = computed(() =>
  isExpanded.value ? 0 : Math.max(props.release.changes.length - SHOWN_CHANGES, 0),
)
const shownChanges = computed(() =>
  hiddenCount.value > 0 ? props.release.changes.slice(0, SHOWN_CHANGES) : props.release.changes,
)

/* -------------------------------- Handlers -------------------------------- */
function onExpand(): void {
  isExpanded.value = true
}
</script>

<template>
  <IslandCard :title="words.releaseTitle(props.release.version, props.isInstalled)">
    <template #aside>
      <time :datetime="props.release.date">{{ formatAuditDate(props.release.date) }}</time>
    </template>
    <ul v-if="props.release.changes.length > 0" class="plugin-release__changes">
      <li v-for="(change, index) in shownChanges" :key="index">{{ change }}</li>
    </ul>
    <Prose
      v-else-if="props.release.notes"
      class="plugin-release__notes"
      :text="props.release.notes"
    />
    <button v-if="hiddenCount > 0" type="button" class="plugin-release__more" @click="onExpand">
      {{ words.releaseMoreChanges(hiddenCount) }}
    </button>
    <p v-if="props.audit" class="plugin-release__audit">
      <span>{{ words.releaseAudit }}</span>
      <time :datetime="props.audit.auditedAt">{{ formatAuditDate(props.audit.auditedAt) }}</time>
      <code class="plugin-release__commit">{{ props.audit.commit.slice(0, 7) }}</code>
      <strong class="plugin-release__result" :data-status="props.audit.status">
        {{ words.releaseAuditResult(props.audit.status, props.audit.findings.length) }}
      </strong>
    </p>
  </IslandCard>
</template>

<style scoped>
.plugin-release__changes {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  margin: 0;
  padding-block: var(--settings-row-pad);
  padding-inline: 0;
  list-style: none;
  color: var(--numen-ink);
  overflow-wrap: anywhere;
}

.plugin-release__changes > li {
  display: grid;
  grid-template-columns: 1.25rem minmax(0, 1fr);
}

.plugin-release__changes > li::before {
  content: '';
  inline-size: 0.3125rem;
  block-size: 0.3125rem;
  margin-block-start: 0.55em;
  border-radius: 50%;
  background: var(--numen-hushed);
}

.plugin-release__notes {
  padding-block: var(--settings-row-pad);
}

.plugin-release__more {
  margin-block-end: var(--settings-row-pad);
  padding: 0;
  border: none;
  background: none;
  color: var(--numen-ink);
  font: inherit;
  text-decoration-line: underline;
  text-underline-offset: 0.15em;
  cursor: pointer;
}

.plugin-release__audit {
  display: grid;
  grid-template-columns: 6rem 7rem 5rem minmax(0, 1fr);
  align-items: baseline;
  gap: 0.25rem 1rem;
  margin: 0;
  padding-block: var(--settings-row-pad);
  border-block-start: var(--numen-stroke) solid var(--numen-rule);
  color: var(--numen-hushed);
}

.plugin-release__commit {
  font-family: var(--numen-font-mono);
  font-size: var(--numen-text-2);
}

.plugin-release__result {
  font-weight: 600;
}

.plugin-release__result[data-status='pass'] {
  color: var(--numen-positive);
}

.plugin-release__result[data-status='warn'] {
  color: var(--numen-caution-fg);
}

.plugin-release__result[data-status='fail'] {
  color: var(--numen-alarm);
}

@container settings (max-width: 34rem) {
  .plugin-release__audit {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
