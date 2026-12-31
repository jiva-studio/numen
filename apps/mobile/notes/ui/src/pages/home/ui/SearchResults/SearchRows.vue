<script setup lang="ts">
import { GroupHeading } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import type { SearchSection } from '../../model/useSearchRows'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ sections: readonly SearchSection[]; isSearching: boolean }>()
defineSlots<{
  default: (props: { key: string; row: SearchSection['rows'][number] }) => void
  actions?: () => void
}>()
</script>

<template>
  <div v-if="sections.length">
    <section v-for="section in sections" :key="section.title" :aria-label="t(section.title)">
      <div class="search-rows__bar">
        <GroupHeading class="search-heading" :title="t(section.title)" />
        <slot name="actions" />
      </div>
      <TransitionGroup
        name="search-row"
        tag="div"
        class="search-row-list"
        :css="isSearching"
        :appear="isSearching"
      >
        <slot v-for="row in section.rows" :key="row.file.path" :row="row" />
      </TransitionGroup>
    </section>
  </div>
</template>

<style scoped src="../searchRows.css"></style>

<style scoped>
.search-rows__bar {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
}
</style>
