<script setup lang="ts">
/**
 * The page of a plugin the catalog offers and this installation does not have. The application
 * has no installer, so the page describes the plugin, its code audits and the report of the registry,
 * and offers no action.
 */
import { PluginDetail as PluginDetailView, type ManagedPlugin } from '@numen/plugin-manager'
import { usePluginRegistry } from '../../model/usePluginRegistry'
import type { InstallationPlugin } from '../../types'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{
  plugin: ManagedPlugin
  manager: Pick<InstallationPlugin, 'getAudits' | 'getReport'>
}>()

const emit = defineEmits<{
  (e: 'back'): void
}>()

/* --------------------------------- State ---------------------------------- */
const shown = usePluginRegistry({
  getPluginId: () => props.plugin.id,
  getPlugin: () => props.plugin,
  getManager: () => props.manager,
})

/* -------------------------------- Handlers -------------------------------- */
function onBack(): void {
  emit('back')
}
</script>

<template>
  <PluginDetailView
    v-if="shown"
    :plugin="shown"
    :is-enabled="false"
    :data-file-count="0"
    problem=""
    :can-install="false"
    :has-settings="false"
    @back="onBack"
  />
</template>
