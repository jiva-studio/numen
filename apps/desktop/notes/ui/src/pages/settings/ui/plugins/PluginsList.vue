<script setup lang="ts">
/**
 * The plugin list of the settings tab under the heading of the first level: the plugin manager
 * drawn over the installation's plugins, the catalog and the enabled settings.
 */
import { PluginsList as PluginsListView, PluginSearch, SettingsPage } from '@numen/plugin-manager'
import { usePluginsList } from '../../model/usePluginsList'
import type { PluginsListProps } from './PluginsList.types'
import { t } from '@/shared/lib/t'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<PluginsListProps>()

const emit = defineEmits<{
  (e: 'select-plugin', pluginId: string): void
  (e: 'update:query', query: string): void
}>()

/* --------------------------------- State ---------------------------------- */
const {
  searchQuery,
  managed,
  enabled,
  setEnabled: onTogglePlugin,
} = usePluginsList({
  getSettings: () => props.settings,
  getCatalog: () => props.catalog,
  getQuery: () => props.query,
  listPlugins: () => props.plugins,
  updateQuery: (query) => emit('update:query', query),
})

/* -------------------------------- Handlers -------------------------------- */
function onSelectPlugin(pluginId: string): void {
  emit('select-plugin', pluginId)
}
</script>

<template>
  <SettingsPage :path="[t('common.settings')]">
    <template v-if="managed.length > 0" #actions>
      <PluginSearch v-model="searchQuery" />
    </template>
    <div class="plugins-page">
      <PluginsListView
        :query="searchQuery"
        :plugins="managed"
        :has-shortcuts="props.hasShortcuts === true"
        :enabled="enabled"
        :health="props.health ?? {}"
        :paid-products="props.paidProducts ?? []"
        @select-plugin="onSelectPlugin"
        @toggle-enabled="onTogglePlugin"
      />
    </div>
  </SettingsPage>
</template>

<style scoped>
.plugins-page {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}
</style>
