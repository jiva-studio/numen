<script setup lang="ts">
/** The line of a search with no rows to show: that it is still running, or that nothing matches. */
import { Spinner } from '@numen/ui'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ isPending?: boolean | undefined }>()
</script>

<template>
  <p class="search-status" role="status">
    <span class="search-status__lead"><Spinner v-if="isPending" /></span>
    {{ isPending ? t('home.searching') : t('common.noMatches') }}
  </p>
</template>

<style scoped>
.search-status {
  display: flex;
  flex: none;
  gap: var(--numen-sheet-row-pad);
  align-items: center;
  box-sizing: border-box;
  block-size: var(--numen-sheet-row);
  margin: 0;
  padding: 0.5rem var(--numen-sheet-row-pad);
  color: var(--numen-hushed);
}

.search-status__lead {
  display: grid;
  flex: none;
  place-items: center;
  inline-size: var(--numen-sheet-lead);
}
</style>
