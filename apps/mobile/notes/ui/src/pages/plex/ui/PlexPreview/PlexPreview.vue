<script setup lang="ts">
/**
 * The plex in small, for the sheet of a setting of the plex: the main-pane kind the plugins registered, opened on
 * `path` with the stylesheet of its plugin, so it is drawn with the settings the plugin holds now.
 */
import { computed } from 'vue'
import { usePluginStyles, type AnyTabKind } from '@numen/plugin-host'
import PlexPage from '../PlexPage/PlexPage.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  kinds: readonly AnyTabKind[]
  styles: Parameters<typeof usePluginStyles>[0]
  path: string | null
  isLoading?: boolean
  failure?: string
}>()

/* --------------------------------- State ---------------------------------- */
const kind = computed(
  () =>
    props.kinds.find((one) => one.display?.placement?.pane === 'main') ?? props.kinds.at(0) ?? null,
)
usePluginStyles(props.styles, () =>
  props.kinds.flatMap((one) => (one.pluginId ? [{ pluginId: one.pluginId }] : [])),
)
</script>

<template>
  <div class="plex-preview" data-testid="plex-preview">
    <PlexPage :kind="kind" :path="path" :is-loading="isLoading" :failure="failure ?? ''" />
  </div>
</template>

<style scoped>
.plex-preview {
  position: relative;
  /* On a short screen it is lower, so the sheet fits without scrolling. */
  flex: none;
  block-size: min(14rem, max(8rem, 100dvh - 34rem));
  margin-block-end: 0.25rem;
  overflow: hidden;
  border-radius: var(--numen-radius-sheet-row);
  background: var(--numen-surface);
}
</style>
