<script setup lang="ts">
/**
 * The application: starts the core once and draws the home screen of the vault the core opened, with the plex of
 * the plugins and the Numen Sync screen in it. Once the core opened another vault the home screen is drawn again
 * for it, so every part asks for the new vault. A core that does not start is said in place of the screen.
 */
import { ref } from 'vue'
import { Button } from '@numen/ui'
import type { Vault } from '@/entities/vault'
import { useAppStart } from '@/features/app-start'
import { DictationLanguageSetting, useDictation, useDictationLanguage } from '@/features/dictation'
import { createDevicePreferences } from '@/shared/api/devicePreferences'
import { HomeScreen } from '@/pages/home'
import { PlexTab } from '@/pages/plex'
import { SyncPage } from '@/pages/sync'
import { startMobileApp } from './startMobileApp'

/* --------------------------------- State ---------------------------------- */
const { value: services, errorMessage: startError } = useAppStart(startMobileApp)
const message = ref('')
const language = useDictationLanguage(createDevicePreferences())
const dictation = useDictation(
  message,
  () => services.value?.dictation,
  () => language.language.value,
)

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
        dictation: { error: dictation.error.value, isFinishing: dictation.isFinishing.value },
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
      <template #sync="{ isDictationOpen, openDictation }">
        <SyncPage
          v-show="!isDictationOpen"
          :identity="services.identity"
          :sync="services.sync"
          :words="services.words"
        >
          <template #preferences>
            <Button
              class="app__settings-action"
              variant="outline"
              data-testid="open-dictation-settings"
              @click="openDictation"
            >
              Dictation
            </Button>
          </template>
        </SyncPage>
        <section v-if="isDictationOpen" data-testid="dictation-settings">
          <h1 class="app__settings-title">Dictation</h1>
          <DictationLanguageSetting
            :language="language.language.value"
            :is-busy="language.isBusy.value"
            :error="language.error.value"
            @select="language.save"
          />
        </section>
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

.app__settings-action {
  display: flex;
  inline-size: 100%;
  max-inline-size: 36rem;
  min-block-size: 3rem;
  margin: 0 auto 1.5rem;
}

.app__settings-title {
  margin: 0 0.25rem 1.5rem;
  font-size: var(--numen-phone-title);
  font-weight: var(--numen-weight-bold);
  letter-spacing: var(--numen-tracking-tighter);
}

.app__error {
  margin: 0;
  padding: 4rem 1.5rem;
  color: var(--numen-alarm);
  line-height: var(--numen-line-height-relaxed);
}
</style>
