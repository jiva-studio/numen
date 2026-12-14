<script setup lang="ts">
/**
 * One check the registry ran on a plugin: an icon of its status, its name, and its detail line by
 * line under the name. Given a provenance, the row adds the source commit of the build and the link
 * to its build log.
 */
import { CircleCheck, CircleMinus, Info, OctagonAlert, TriangleAlert } from '@lucide/vue'
import type { PluginProvenance } from './plugins'
import { getCheckName } from './quality'
import type { PluginCheck, PluginCheckStatus } from './report'
import { PLUGIN_WORDS as words } from './words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  check: PluginCheck
  provenance: PluginProvenance | null
}>()

/* --------------------------------- State ---------------------------------- */
const STATUS_ICONS = {
  pass: CircleCheck,
  warn: TriangleAlert,
  fail: OctagonAlert,
  info: Info,
  skipped: CircleMinus,
} satisfies Record<PluginCheckStatus, unknown>
</script>

<template>
  <li class="plugin-check-row">
    <component
      :is="STATUS_ICONS[props.check.status]"
      class="plugin-check-row__status"
      :data-status="props.check.status"
      :size="16"
      :stroke-width="1.75"
      role="img"
      :aria-label="words.checkStatus[props.check.status]"
      :title="words.checkStatus[props.check.status]"
    />
    <span class="plugin-check-row__label">
      <span class="plugin-check-row__name">{{ getCheckName(props.check.id) }}</span>
      <span
        v-for="(line, index) in props.check.detail.split('\n')"
        :key="index"
        class="plugin-check-row__note"
      >
        {{ line }}
      </span>
      <span v-if="props.provenance" class="plugin-check-row__note plugin-check-row__provenance">
        {{ words.sourceCommit }}
        <code class="plugin-check-row__commit">{{ props.provenance.commit.slice(0, 7) }}</code>
        <a
          v-if="props.provenance.runUrl"
          class="plugin-check-row__link"
          :href="props.provenance.runUrl"
          target="_blank"
          rel="noopener"
        >
          {{ words.buildLog }}
        </a>
      </span>
    </span>
  </li>
</template>

<style scoped>
.plugin-check-row {
  display: flex;
  align-items: flex-start;
  gap: 0.625rem;
  box-sizing: border-box;
  min-block-size: var(--settings-row-min);
  padding-block: var(--settings-row-pad);
  border-block-end: var(--numen-stroke) solid var(--numen-rule);
}

.plugin-check-row:last-child {
  border-block-end: none;
}

.plugin-check-row__status {
  flex: none;
  margin-block-start: 0.125rem;
  color: var(--numen-hushed);
}

.plugin-check-row__status[data-status='pass'] {
  color: var(--numen-positive);
}

.plugin-check-row__status[data-status='warn'] {
  color: var(--numen-caution-fg);
}

.plugin-check-row__status[data-status='fail'] {
  color: var(--numen-alarm);
}

.plugin-check-row__label {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-inline-size: 0;
}

.plugin-check-row__name {
  color: var(--numen-ink);
}

.plugin-check-row__note {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  overflow-wrap: anywhere;
}

.plugin-check-row__provenance {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0.25rem 0.5rem;
}

.plugin-check-row__commit {
  font-family: var(--numen-font-mono);
}

.plugin-check-row__link {
  color: var(--numen-ink);
  text-decoration-line: underline;
  text-underline-offset: 0.15em;
}
</style>
