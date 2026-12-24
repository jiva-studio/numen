<script setup lang="ts">
/**
 * The Plex tab: the main-pane kind the plugins registered, drawn on `path`, the note opened last, with the stylesheet
 * of its plugin; `shownPath` is the note the tab says it shows. While no kind is registered the page shows
 * that the plugins are loading or why there is no plex, and `errorMessage` waits until the plex is drawn. Each change of
 * the vault is emitted as `change`, which the app passes to the plugins.
 */
import { computed } from 'vue'
import { usePluginStyles, type VaultChangeEvent } from '@numen/plugin-host'
import { useVaultChanges } from '@/entities/vault'
import PlexPage from '../PlexPage/PlexPage.vue'
import type { PlexTabProps } from './PlexTab.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<PlexTabProps>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ change: [event: VaultChangeEvent] }>()

/* --------------------------------- State ---------------------------------- */
const kind = computed(
  () =>
    props.kinds.find((one) => one.display?.placement?.pane === 'main') ?? props.kinds.at(0) ?? null,
)
useVaultChanges(props.watch, (event) => emit('change', event))
usePluginStyles(props.styles, () =>
  props.kinds.flatMap((one) => (one.pluginId ? [{ pluginId: one.pluginId }] : [])),
)
</script>

<template>
  <p v-if="kind && errorMessage" role="alert" class="plex-tab__error">{{ errorMessage }}</p>
  <PlexPage
    :kind="kind"
    :path="path"
    :shown-path="shownPath ?? null"
    :is-loading="isLoading"
    :failure="failure ?? ''"
  />
</template>

<style scoped>
.plex-tab__error {
  position: absolute;
  z-index: 1;
  inset-inline: 0.75rem;
  inset-block-start: max(0.75rem, env(safe-area-inset-top));
  margin: 0;
  padding: 0.75rem 1rem;
  border-radius: var(--numen-radius-sheet);
  background: var(--numen-alarm-bg);
  color: var(--numen-alarm);
}
</style>
