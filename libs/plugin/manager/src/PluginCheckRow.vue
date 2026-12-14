<script setup lang="ts">
/**
 * One check the registry ran on a plugin: its status, its name and its detail line by line. Given a
 * provenance, the row adds the source commit of the build and the link to its build log.
 */
import type { PluginProvenance } from './plugins'
import { getCheckName } from './quality'
import type { PluginCheck } from './report'
import { PLUGIN_WORDS as words } from './words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  check: PluginCheck
  provenance: PluginProvenance | null
}>()
</script>

<template>
  <li class="plugin-check-row">
    <strong class="plugin-check-row__status" :data-status="props.check.status">
      {{ words.checkStatus[props.check.status] }}
    </strong>
    <span class="plugin-check-row__name">{{ getCheckName(props.check.id) }}</span>
    <span class="plugin-check-row__detail">
      <span v-for="(line, index) in props.check.detail.split('\n')" :key="index">{{ line }}</span>
      <span v-if="props.provenance" class="plugin-check-row__provenance">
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
  grid-template-columns: 4.5rem 11rem minmax(0, 1fr);
}

.plugin-check-row__status {
  font-weight: 600;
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

.plugin-check-row__detail {
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
  min-inline-size: 0;
  color: var(--numen-hushed);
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
  font-size: var(--numen-text-2);
}

.plugin-check-row__link {
  color: var(--numen-ink);
  text-decoration-line: underline;
  text-underline-offset: 0.15em;
}

@container settings (max-width: 34rem) {
  .plugin-check-row {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
