<script setup lang="ts">
/**
 * The settings tab: every numen.json setting the user can change, grouped by
 * the part of the application it governs.
 */
import { computed } from 'vue'
import type { SettingsTabState } from '../types'
import { useLicensesPage } from '@/features/license-settings'
import { groupManagedHealth } from '../lib/pluginHealth'
import { useIdentityPage } from '../model/useIdentityPage'
import { useSettingsTab } from '../model/useSettingsTab'
import SystemDetail from './SystemDetail.vue'
import { ConnectionsPage } from '@/features/connection-settings'
import { ShortcutsPage } from '@/features/hotkeys'
import IdentityAndLicensesPage from './identity/IdentityAndLicensesPage.vue'
import { AvailablePluginDetail, PluginsList, PluginDetail } from './plugins'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ state: SettingsTabState }>()

/* --------------------------------- State ---------------------------------- */
const { installation, initialSearchQuery } = props.state
const health = computed(() =>
  groupManagedHealth(installation.plugin.health.items.value, installation.plugin.health),
)
useLicensesPage(() => installation.licenses)
const { paidProducts } = useIdentityPage(
  () => installation.licenses,
  () => installation.plugin,
)
const {
  selectedPluginId,
  plugins,
  uninstalled,
  selectedPlugin,
  marked,
  selectPlugin,
  updateQuery,
  goBack,
} = useSettingsTab(props.state)
</script>

<template>
  <div class="settings">
    <div class="settings__page">
      <div class="settings__main">
        <SystemDetail
          v-if="
            selectedPluginId === 'system' ||
            selectedPluginId === 'appearance' ||
            selectedPluginId === 'editor' ||
            selectedPluginId === 'search'
          "
          :key="selectedPluginId"
          :section="selectedPluginId"
          :settings="installation.settings"
          :manager="installation.plugin"
          :connections="installation.connections"
          :vector-recipes="installation.vectorRecipes"
          @back="goBack"
          @open-connections="selectPlugin('connections')"
        />
        <ShortcutsPage
          v-else-if="selectedPluginId === 'shortcuts' && installation.shortcuts"
          :settings="installation.shortcuts"
          @back="goBack"
        />
        <ConnectionsPage
          v-else-if="selectedPluginId === 'connections'"
          :connections="installation.connections"
          @back="goBack"
        />
        <IdentityAndLicensesPage
          v-else-if="selectedPluginId === 'identity'"
          :identity="installation.identity"
          :licenses="installation.licenses"
          :plugin="installation.plugin"
          :marked-setting="marked"
          @back="goBack"
        />
        <PluginDetail
          v-else-if="selectedPlugin"
          :key="selectedPlugin.id"
          :settings="installation.settings"
          :manager="installation.plugin"
          :connections="installation.connections"
          :plugin="selectedPlugin"
          :marked-setting="marked"
          @back="goBack"
          @open-connections="selectPlugin('connections')"
        />
        <AvailablePluginDetail
          v-else-if="uninstalled"
          :plugin="uninstalled"
          :manager="installation.plugin"
          @back="goBack"
        />
        <PluginsList
          v-else
          :has-shortcuts="installation.shortcuts !== undefined"
          :settings="installation.settings"
          :catalog="installation.plugin.catalog.value"
          :query="initialSearchQuery"
          :plugins="plugins"
          :health="health"
          :paid-products="paidProducts"
          @select-plugin="selectPlugin"
          @update:query="updateQuery"
        />
      </div>
    </div>
  </div>
</template>

<style scoped>
.settings {
  display: flex;
  flex-direction: column;
  block-size: 100%;
  min-block-size: 0;
  font-family: var(--numen-font-sans);
  font-size: var(--numen-font-size);
  line-height: var(--numen-line-height);
  color: var(--numen-ink);
}

.settings__page,
.settings__main {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-block-size: 0;
}
</style>
