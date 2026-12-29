<script setup lang="ts">
/**
 * The System, the Appearance or the Editor page: the heading and the settings the core declares for
 * the owner `app` that belong to the page, drawn by the renderer of the plugins, in the islands of
 * the groups the core declares. Appearance holds
 * the `appearance.*` settings and Editor the `editor.*` ones; System holds the rest, the settings of connection rows below them as
 * the plugin pages draw them, and the path of the numen.json configuration file.
 */
import { computed } from 'vue'
import { SettingsPage } from '@numen/plugin-manager'
import { PluginSettings, type InstallationSettings } from '@/features/plugin-settings'
import HistoryData from './HistoryData.vue'
import PluginConnectionSections from './plugins/PluginConnectionSections.vue'
import SearchVectorRecipes from './SearchVectorRecipes.vue'
import { getAppSettingPage, type AppSettingPage } from '../lib/appSettingPage'
import type { PluginInfo } from '@/entities/settings'
import type { InstallationConnections } from '@/features/connection-settings'
import type { VectorRecipesApi } from '@/features/vector-recipes'
import type { InstallationPlugin } from '../types'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  settings: InstallationSettings
  manager: InstallationPlugin
  connections: InstallationConnections
  vectorRecipes: VectorRecipesApi
  section: AppSettingPage
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (e: 'back'): void
  (e: 'open-connections'): void
}>()

/* --------------------------------- State ---------------------------------- */
/** The owner the core declares the settings of the shell under. */
const owner = computed<PluginInfo>(() => ({
  id: 'app',
  name: 'app',
  version: '',
  description: '',
  isActive: true,
  capabilities: [],
  hasFrontend: false,
  hasBackend: false,
  settings: props.settings.app.value.filter(
    (one) => getAppSettingPage(one.key) === props.section,
  ),
  settingGroups: props.manager.appGroups.value,
}))

/* -------------------------------- Handlers -------------------------------- */
function onBack(): void {
  emit('back')
}
</script>

<template>
  <SettingsPage :path="[t('common.settings'), t(`settings.${props.section}`)]" @open="onBack">
    <div class="system-detail">
      <PluginConnectionSections
        v-if="props.section === 'search'"
        :settings="props.settings"
        :host="props.manager"
        :connections="props.connections"
        :plugin="owner"
        @open-connections="emit('open-connections')"
      />

      <PluginSettings
        :settings="props.settings"
        :host="props.manager"
        :plugin="owner"
        :marked="[]"
        :focused="null"
      />

      <HistoryData v-if="props.section === 'system'" :files="props.manager.files" />

      <SearchVectorRecipes v-if="props.section === 'search'" :api="props.vectorRecipes" />

      <PluginConnectionSections
        v-if="props.section === 'system'"
        :settings="props.settings"
        :host="props.manager"
        :connections="props.connections"
        :plugin="owner"
        @open-connections="emit('open-connections')"
      />

      <p v-if="props.section === 'system'" class="system-detail__file">
        {{ props.settings.file.value || t('settings.file') }}
      </p>
    </div>
  </SettingsPage>
</template>

<style scoped>
.system-detail {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 1rem;
}

.system-detail__file {
  min-inline-size: 0;
  margin: 0;
  padding-inline: var(--settings-card-pad);
  color: var(--numen-hushed);
  font-size: var(--numen-text-1);
  overflow-wrap: anywhere;
}
</style>
