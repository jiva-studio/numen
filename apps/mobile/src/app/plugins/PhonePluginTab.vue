<script setup lang="ts">
/**
 * The tab a plugin draws on the phone: starts the plugins the page package carries once, tells them of each change
 * of the vault, and draws the main-pane kind they register on `lastPath`, the note opened last. A note the plugin
 * opens emits `open`.
 */
import { computed, onMounted, ref, toRef } from 'vue'
import type { VaultNotes, VaultRelations } from '@numen/plugin-sdk'
import { usePluginStyles } from '@numen/plugin-loader'
import type { NoteApi } from '@/entities/note'
import { useVaultChanges, type WatchVaultChanges } from '@/entities/vault'
import { PlexPage } from '@/pages/plex'
import { formatError } from '@/shared/api/errors'
import { createPhonePluginHost } from './createPhonePluginHost'
import { createPhoneWorkspace } from './createPhoneWorkspace'
import { readShippedPluginIds, startPhonePlugins } from './startPhonePlugins'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  notes: NoteApi
  vaultNotes: VaultNotes
  relations: VaultRelations
  watchVault: WatchVaultChanges
  lastPath: string | null
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string] }>()

/* --------------------------------- State ---------------------------------- */
const errorMessage = ref('')
const showError = (text: string): void => {
  errorMessage.value = text
}
const phone = createPhonePluginHost({
  workspace: createPhoneWorkspace({
    lastPath: toRef(props, 'lastPath'),
    readOpeningPath: () => props.notes.getOpeningPath(),
    open: (path) => emit('open', path),
    showError,
  }),
  notes: props.vaultNotes,
  relations: props.relations,
  onError: (_pluginId, error) => showError(formatError(error)),
})
const kind = computed(
  () =>
    phone.kinds.value.find((one) => one.display?.placement?.pane === 'main') ??
    phone.kinds.value.at(0) ??
    null,
)

useVaultChanges(props.watchVault, phone.emitVaultChange)
usePluginStyles(phone.styles, () =>
  phone.kinds.value.flatMap((one) => (one.pluginId ? [{ pluginId: one.pluginId }] : [])),
)
onMounted(() => {
  startPhonePlugins(phone, readShippedPluginIds()).catch((why: unknown) => showError(formatError(why)))
})
</script>

<template>
  <p v-if="errorMessage" role="alert" class="ion-padding">{{ errorMessage }}</p>
  <PlexPage :kind="kind" :path="lastPath" />
</template>
