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
import PluginReleaseAudit from './PluginReleaseAudit.vue'
import type { PluginAudit } from './plugins'
import type { PluginRelease } from './report'
import { t } from './t'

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
  <IslandCard
    :title="
      props.isInstalled
        ? t('release.installed', { version: props.release.version })
        : props.release.version
    "
  >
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
      {{ t('release.moreChanges', { count: hiddenCount }) }}
    </button>
    <PluginReleaseAudit v-if="props.audit" :audit="props.audit" />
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
</style>
