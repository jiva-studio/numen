<script setup lang="ts">
/**
 * The Quality tab of a plugin page, from the report the public registry publishes: the checks it ran,
 * the build provenance row with the source commit and the build log; the tests, mutation score,
 * coverage and stories of Go and TypeScript; the direct dependencies; and their known
 * vulnerabilities. A group the registry publishes nothing of is left out.
 */
import { computed } from 'vue'
import { IslandCard } from '@numen/ui'
import PluginCheckRow from './PluginCheckRow.vue'
import PluginTestTable from './PluginTestTable.vue'
import type { PluginProvenance } from './plugins'
import { getCheckSummary, getTestRows } from './quality'
import type { PluginCheck, PluginReport } from './report'
import { PLUGIN_WORDS as words } from './words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  report: PluginReport
  provenance?: PluginProvenance | null
}>()

/* --------------------------------- State ---------------------------------- */
const checkSummary = computed(() => getCheckSummary(props.report.checks))
const testRows = computed(() => (props.report.quality ? getTestRows(props.report.quality) : []))
const dependencies = computed(() => props.report.dependencies)
const dependencySummary = computed(() =>
  dependencies.value
    ? words.dependencySummary(
        dependencies.value.packages.length,
        dependencies.value.indirectGo + dependencies.value.indirectNpm,
      )
    : '',
)

/* -------------------------------- Helpers --------------------------------- */
function getBuildProvenance(check: PluginCheck): PluginProvenance | null {
  const isBuild = check.id === 'attestation' && check.status === 'pass'
  return isBuild && props.provenance?.commit ? props.provenance : null
}
</script>

<template>
  <IslandCard v-if="props.report.checks.length > 0" :title="words.checks">
    <template #aside>{{ checkSummary }}</template>
    <ul class="plugin-quality__rows">
      <PluginCheckRow
        v-for="check in props.report.checks"
        :key="check.id"
        class="plugin-quality__row"
        :check="check"
        :provenance="getBuildProvenance(check)"
      />
    </ul>
  </IslandCard>

  <IslandCard v-if="props.report.quality" :title="words.tests">
    <template v-if="props.report.quality.isReportedByAuthor" #aside>
      {{ words.testsByAuthor }}
    </template>
    <PluginTestTable :rows="testRows" />
  </IslandCard>

  <IslandCard v-if="dependencies" :title="words.dependencies">
    <template #aside>{{ dependencySummary }}</template>
    <ul class="plugin-quality__rows">
      <li
        v-for="one in dependencies.packages"
        :key="`${one.ecosystem}:${one.name}`"
        class="plugin-quality__row plugin-quality__dependency"
      >
        <code class="plugin-quality__code plugin-quality__package">{{ one.name }}</code>
        <span class="plugin-quality__hushed">
          {{ words.ecosystems[one.ecosystem] ?? one.ecosystem }}
        </span>
        <code class="plugin-quality__code plugin-quality__hushed">{{ one.version }}</code>
        <span class="plugin-quality__hushed">{{ one.license || words.licenseUnknown }}</span>
      </li>
    </ul>
  </IslandCard>

  <IslandCard v-if="dependencies" :title="words.vulnerabilities">
    <ul v-if="dependencies.vulnerabilities.length > 0" class="plugin-quality__rows">
      <li
        v-for="one in dependencies.vulnerabilities"
        :key="`${one.id}:${one.name}`"
        class="plugin-quality__row plugin-quality__vulnerability"
      >
        <a class="plugin-quality__link" :href="one.url" target="_blank" rel="noopener">
          {{ one.id }}
        </a>
        <code class="plugin-quality__code plugin-quality__hushed">
          {{ one.name }} {{ one.version }}
        </code>
        <span class="plugin-quality__summary">{{ one.summary }}</span>
      </li>
    </ul>
    <p v-else class="plugin-quality__none">{{ words.noVulnerabilities }}</p>
  </IslandCard>
</template>

<style scoped>
.plugin-quality__rows {
  margin: 0;
  padding: 0;
  list-style: none;
}

.plugin-quality__row {
  display: grid;
  align-items: baseline;
  gap: 0.25rem 1rem;
  box-sizing: border-box;
  min-block-size: var(--settings-row-min);
  padding-block: var(--settings-row-pad);
  border-block-end: var(--numen-stroke) solid var(--numen-rule);
  color: var(--numen-ink);
}

.plugin-quality__row:last-child {
  border-block-end: none;
}

.plugin-quality__dependency {
  grid-template-columns: minmax(0, 1fr) 6rem 7rem 8rem;
}

.plugin-quality__vulnerability {
  grid-template-columns: 9rem 12rem minmax(0, 1fr);
}

.plugin-quality__code {
  font-family: var(--numen-font-mono);
  font-size: var(--numen-text-2);
  overflow-wrap: anywhere;
}

.plugin-quality__package {
  min-inline-size: 0;
}

.plugin-quality__hushed,
.plugin-quality__summary {
  color: var(--numen-hushed);
  overflow-wrap: anywhere;
}

.plugin-quality__link {
  color: var(--numen-ink);
  text-decoration-line: underline;
  text-underline-offset: 0.15em;
}

.plugin-quality__none {
  margin: 0;
  padding-block: var(--settings-row-pad);
  color: var(--numen-hushed);
}

@container settings (max-width: 34rem) {
  .plugin-quality__dependency,
  .plugin-quality__vulnerability {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
