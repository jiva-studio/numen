<script setup lang="ts">
/**
 * What a plugin declares, one titled group per section with the number of its rows in the header:
 * each row its text, a line under it where the section has one, its id or target at the right and
 * the shortcut of a command.
 */
import { IslandCard } from '@numen/ui'
import type { ContributionSection } from './contributions'
import PluginContributionRow from './PluginContributionRow.vue'
import { PLUGIN_WORDS as words } from './words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  sections: readonly ContributionSection[]
  isApple: boolean
}>()
</script>

<template>
  <IslandCard
    v-for="section in props.sections"
    :key="section.kind"
    :title="words.contributionKinds[section.kind]"
  >
    <template #aside>{{ section.rows.length }}</template>
    <ul class="plugin-contributions">
      <PluginContributionRow
        v-for="(row, index) in section.rows"
        :key="`${index}-${row.text}`"
        :row="row"
        :is-apple="props.isApple"
      />
    </ul>
  </IslandCard>
</template>

<style scoped>
.plugin-contributions {
  margin: 0;
  padding: 0;
  list-style: none;
}
</style>
