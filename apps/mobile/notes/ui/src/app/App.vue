<script setup lang="ts">
/**
 * The application: starts the core once and draws the home screen of the vault the core opened, with the plex of
 * the plugins, the Numen Sync screen and the search settings in it. Once the core opened another vault the home
 * screen is drawn again for it, so every part asks for the new vault. A core that does not start is said in place of
 * the screen.
 */
import { ref } from 'vue'
import type { Vault } from '@/entities/vault'
import { useAppStart } from '@/features/app-start'
import { useDictation, useDictationLanguage } from '@/features/dictation'
import { useTabTransition } from '@/features/tab-transition'
import { HomeScreen } from '@/pages/home'
import { PlexTab } from '@/pages/plex'
import { SearchSettingsPage } from '@/pages/search-settings'
import AppSettings from './AppSettings.vue'
import { startMobileApp } from './startMobileApp'

/* --------------------------------- State ---------------------------------- */
const { value: services, errorMessage: startError } = useAppStart(startMobileApp)
const message = ref('')
const language = useDictationLanguage()
const tabTransition = useTabTransition()
const dictation = useDictation(message, () => services.value?.dictation, language.getLanguage)

/* -------------------------------- Handlers -------------------------------- */
function onVaultOpened(vault: Vault): void {
  if (!services.value) return
  dictation.record('cancel')
  message.value = ''
  services.value.focus.clear()
  services.value.openVault.value = vault
}
</script>

<template>
  <main class="app">
    <HomeScreen
      v-if="services"
      :key="services.openVault.value.id"
      v-model:message="message"
      :vault="services.openVault.value"
      :notes="services.notes"
      :files="services.files"
      :menu="services.menu"
      :identity="services.identity"
      :agent="services.agent"
      :watch-vault="services.watchVault"
      :device="{
        ...services.device,
        isSimpleTabTransition: tabTransition.isSimple.value,
        dictation: {
          error: dictation.error.value,
          recognition: dictation.recognition.value,
          isFinishing: dictation.isFinishing.value,
        },
      }"
      :requested="services.focus.requested.value"
      :plex-path="services.focus.plexPath.value"
      @focus="services.focus.setLastPath"
      @vault-opened="onVaultOpened"
      @record="dictation.record"
    >
      <template #plex>
        <PlexTab
          :kinds="services.phone.kinds.value"
          :styles="services.phone.styles"
          :path="services.focus.lastPath.value"
          :shown-path="services.focus.plexPath.value"
          :watch="services.watchVault"
          :error-message="services.focus.errorMessage.value"
          @change="services.phone.emitVaultChange"
        />
      </template>
      <template #sync="{ dictation: settings }">
        <AppSettings
          :identity="services.identity"
          :sync="services.sync"
          :words="services.words"
          :language="language"
          :tab-transition="tabTransition"
          :is-dictation-open="settings.isOpen.value"
          @open-dictation="settings.open"
        />
      </template>
      <template #search-settings>
        <SearchSettingsPage :api="services.searchSettings" :timer="services.device.timer" />
      </template>
    </HomeScreen>
    <p v-else-if="startError" class="app__error" role="alert" data-testid="error">
      {{ startError }}
    </p>
  </main>
</template>

<style scoped>
.app {
  position: fixed;
  inset: 0;
  overflow: hidden;
  background: var(--numen-surface);
  color: var(--numen-ink);
  font-family: var(--numen-font-sans);
  font-size: var(--numen-phone-text);
}

.app__error {
  margin: 0;
  padding: 4rem 1.5rem;
  color: var(--numen-alarm);
  line-height: var(--numen-line-height-relaxed);
}
</style>
