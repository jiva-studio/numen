<script setup lang="ts">
/**
 * The plex in small, for the sheet of a setting of the plex: the sample the plugin of the main-pane kind registered as
 * its settings view, drawn with the settings the plugin holds now.
 */
import { usePluginStyles, type AnyTabKind, type PluginHost } from '@numen/plugin-host'
import { usePlexSample } from '../../model/usePlexSample'
import PlexPage from '../PlexPage/PlexPage.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  kinds: readonly AnyTabKind[]
  styles: Parameters<typeof usePluginStyles>[0]
  getSettingsViews: PluginHost['registered']['getRegisteredSettingsViews']
  isLoading?: boolean
  failure?: string
}>()

/* --------------------------------- State ---------------------------------- */
const { sample, plugins } = usePlexSample(() => props.kinds, props.getSettingsViews)
usePluginStyles(props.styles, () => plugins.value)
</script>

<template>
  <div class="plex-preview" data-testid="plex-preview">
    <component :is="sample.component" v-if="sample" />
    <PlexPage v-else :kind="null" :path="null" :is-loading="isLoading" :failure="failure ?? ''" />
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
