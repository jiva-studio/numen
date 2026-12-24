<script setup lang="ts">
/**
 * The Plex tab: the main-pane kind the plugins registered, drawn on `path`, the note opened last, with the stylesheet
 * of its plugin; `shownPath` is the note the tab says it shows. While no kind is registered the page shows
 * that the plugins are loading or why there is no plex, and `pluginFailure` is emitted as `plugin-failed` once the plex is
 * drawn. Each change of the vault is emitted as `change`, which the app passes to the plugins.
 */
import { computed, watchEffect } from 'vue'
import { usePluginStyles, type VaultChangeEvent } from '@numen/plugin-host'
import { useVaultChanges } from '@/entities/vault'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import PlexPage from '../PlexPage/PlexPage.vue'
import type { PlexTabProps } from './PlexTab.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<PlexTabProps>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  change: [event: VaultChangeEvent]
  'plugin-failed': [failure: ActionFailure]
}>()

/* --------------------------------- State ---------------------------------- */
const kind = computed(
  () =>
    props.kinds.find((one) => one.display?.placement?.pane === 'main') ?? props.kinds.at(0) ?? null,
)
const shownFailure = computed(() => (kind.value ? props.pluginFailure : null))
useVaultChanges(props.watch, (event) => emit('change', event))
usePluginStyles(props.styles, () =>
  props.kinds.flatMap((one) => (one.pluginId ? [{ pluginId: one.pluginId }] : [])),
)

/* --------------------------------- Hooks ---------------------------------- */
watchEffect(() => {
  if (shownFailure.value) emit('plugin-failed', shownFailure.value)
})
</script>

<template>
  <PlexPage
    :kind="kind"
    :path="path"
    :shown-path="shownPath ?? null"
    :is-loading="isLoading"
    :failure="failure ?? ''"
  />
</template>
