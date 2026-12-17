<script setup lang="ts">
/**
 * The files of a vault under its name: the ones opened lately, then all of them by title. A query keeps the files
 * whose title holds it and hides the recent ones.
 */
import { computed } from 'vue'
import { ListRow } from '@numen/mobile-ui'
import { findItems, getItemMeta, type HomeItem, type HomeVault } from '../../lib/home'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ vault: HomeVault; recent: readonly string[]; query: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string] }>()

/* --------------------------------- State ---------------------------------- */
const found = computed(() => findItems(props.vault.items, props.query))
const recentItems = computed(() => (props.query.trim() ? [] : findRecent(props.recent)))

/* -------------------------------- Handlers -------------------------------- */
function onOpen(path: string): void {
  emit('open', path)
}

/* -------------------------------- Helpers --------------------------------- */
function findRecent(paths: readonly string[]): readonly HomeItem[] {
  return paths.flatMap((path) => props.vault.items.filter((item) => item.path === path)).slice(0, 4)
}

function getMeta(item: HomeItem): string {
  return getItemMeta(item, props.vault.name, WORDS.absentMeta)
}
</script>

<template>
  <div class="notes-view">
    <h1 class="notes-view__title">{{ vault.name }}</h1>
    <p v-if="found.length === 0" class="notes-view__none">{{ WORDS.noMatch }}</p>
    <section v-if="recentItems.length > 0" class="notes-view__section">
      <h2 class="notes-view__heading">{{ WORDS.recent }}</h2>
      <ListRow
        v-for="item in recentItems"
        :key="item.path"
        :title="item.title"
        :meta="getMeta(item)"
        :kind="item.kind"
        :is-absent="item.isAbsent ?? false"
        :absent-label="WORDS.absent"
        @open="onOpen(item.path)"
      />
    </section>
    <section v-if="found.length > 0" class="notes-view__section">
      <h2 class="notes-view__heading">{{ WORDS.notes }}</h2>
      <ListRow
        v-for="item in found"
        :key="item.path"
        :title="item.title"
        :meta="getMeta(item)"
        :kind="item.kind"
        :is-absent="item.isAbsent ?? false"
        :absent-label="WORDS.absent"
        @open="onOpen(item.path)"
      />
    </section>
  </div>
</template>

<style scoped>
.notes-view {
  box-sizing: border-box;
  block-size: 100%;
  overflow-y: auto;
  padding: 4rem 1.25rem calc(var(--numen-float-above) + 2rem);
}

.notes-view__title {
  margin: 0 0.25rem 1.5rem;
  font-size: var(--numen-phone-title);
  font-weight: var(--numen-weight-bold);
  letter-spacing: var(--numen-tracking-tighter);
}

.notes-view__none {
  margin: 2.5rem 0.25rem;
  color: var(--numen-hushed);
}

.notes-view__section {
  display: flex;
  flex-direction: column;
  margin-block-end: 1.75rem;
}

.notes-view__heading {
  margin: 0 0.25rem 0.25rem;
  padding-block-end: 0.25rem;
  border-block-end: 1px solid var(--numen-rule);
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-semibold);
  letter-spacing: var(--numen-caps-tracking);
  text-transform: uppercase;
}
</style>
