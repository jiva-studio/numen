<script setup lang="ts">
/**
 * The Plex tab: the pane of the tab kind a plugin registered, opened on `path`, the note last opened. While no kind
 * is registered it says so.
 */
import type { AnyTabKind } from '@numen/plugin-host'
import { usePluginTab } from '../../model/usePluginTab'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ kind: AnyTabKind | null; path: string | null }>()

/* --------------------------------- State ---------------------------------- */
const { state } = usePluginTab(
  () => props.kind,
  () => props.path,
)
</script>

<template>
  <div v-if="kind" class="plex" data-testid="plex">
    <component :is="kind.pane" v-if="state" :state="state" />
  </div>
  <p v-else class="plex__empty" data-testid="plex-empty">{{ WORDS.empty }}</p>
</template>

<style scoped>
.plex {
  position: absolute;
  inset: 0;
}

.plex__empty {
  margin: 0;
  padding: 4rem 1.5rem;
  color: var(--numen-hushed);
}
</style>
