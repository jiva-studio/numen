<script setup lang="ts">
/**
 * The application: starts the core once and draws the home screen of the vault the core opened, with the plex of
 * the plugins and the settings of the phone in it, whose sheets of the plex settings draw the plex in small. Once the core opened another vault the home
 * screen is drawn again for it, so every part asks for the new vault. A core that the phone unloaded while the app
 * was away is started again when the app is shown, and the screen is drawn over it anew; a core that does not start
 * fills the screen with the reason and Try again. A plan chosen on the page of the app in the store opens the page of the
 * subscription.
 */
import { computed, defineComponent, h, markRaw, ref } from 'vue'
import { Unplug } from '@lucide/vue'
import { ErrorScreen } from '@numen/mobile-ui'
import { useUsageRefresh } from '@/entities/usage'
import type { Vault } from '@/entities/vault'
import { useRetentionRefresh } from '@/features/agent-chat'
import { useAppLanguage } from '@/features/app-language'
import { useAppStart } from '@/features/app-start'
import { useDictation, useDictationLanguage } from '@/features/dictation'
import { useChosenPlan, useUnfinishedPurchases } from '@/features/store-purchase'
import { useTabTransition } from '@/features/tab-transition'
import { HomeScreen } from '@/pages/home'
import { PlexPreview, PlexTab } from '@/pages/plex'
import { SettingsScreen, type SettingsApis } from '@/pages/settings'
import { hasCoreMoved } from '@/shared/api/clients'
import { t } from '@/shared/lib/t'
import { openLink } from './links'
import { startMobileApp } from './startMobileApp'

/* --------------------------------- State ---------------------------------- */
const {
  value: services,
  errorMessage: startError,
  isStarting,
  retry,
} = useAppStart(startMobileApp, {
  isGone: (started) => hasCoreMoved(started.wire),
  close: (started) => started.close(),
})
const message = ref('')
const getLanguage = useDictationLanguage(() => services.value?.settingsState.settings)
const tabTransition = useTabTransition()
const appLanguage = useAppLanguage()
useUsageRefresh(() => services.value?.menu.usage)
useRetentionRefresh(() => services.value?.chatSettings)
useUnfinishedPurchases(() => services.value?.account.purchases)
const chosenPlan = useChosenPlan(() => services.value?.account.purchases.store)
const dictation = useDictation(message, () => services.value?.dictation, getLanguage)
const plexPreview = markRaw(
  defineComponent(() => () => {
    const started = services.value
    if (!started) return null
    return h(PlexPreview, {
      kinds: started.phone.kinds.value,
      styles: started.phone.styles,
      getSettingsViews: started.phone.getSettingsViews,
      isLoading: started.phone.loading.isLoading.value,
      failure: started.phone.loading.tabFailure.value,
    })
  }),
)
const settingsApis = computed<SettingsApis | undefined>(() =>
  services.value
    ? {
        state: services.value.settingsState,
        identity: services.value.identity,
        sync: services.value.sync,
        vaultSync: services.value.menu.sync,
        syncedData: services.value.syncedData,
        vaults: services.value.menu.vaults,
        words: services.value.words,
        settings: services.value.account.settings,
        subscription: services.value.account.subscription,
        purchases: services.value.account.purchases,
        chosenPlan,
        usage: services.value.menu.usage,
        aiPermission: services.value.agent.permission,
        health: services.value.menu.health,
        cloudData: services.value.account.cloudData,
        search: services.value.searchSettings,
        chatSettings: services.value.chatSettings,
        historyData: services.value.historyData,
        timer: services.value.device.timer,
        tabTransition,
        appLanguage,
        themes: services.value.themes,
        openLink,
        onVaultOpen: onVaultOpened,
        onVaultRename: services.value.onVaultRename,
        legal: services.value.account.legal,
        previews: { plex: plexPreview },
      }
    : undefined,
)

/* -------------------------------- Handlers -------------------------------- */
function onVaultOpened(vault: Vault): void {
  if (!services.value) return
  dictation.record('cancel')
  message.value = ''
  services.value.focus.clear()
  services.value.settingsState.clearVault()
  services.value.openVault.value = vault
}

/* -------------------------------- Helpers --------------------------------- */
function getLevel(): number {
  return dictation.level.value
}
</script>

<template>
  <main class="app">
    <HomeScreen
      v-if="services"
      :key="`${services.wire.origin} ${services.wire.token} ${services.openVault.value.id}`"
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
          recognition: dictation.recognition.value,
          isRecording: dictation.isRecording.value,
          isFinishing: dictation.isFinishing.value,
          getLevel,
        },
        dictationError: dictation.error.value,
        refusedDictation: dictation.refused.value,
        isMicrophoneUndecided: services.dictation.isMicrophoneUndecided,
        subscriptionRequest: chosenPlan,
      }"
      :plugins="{
        kinds: services.phone.kinds.value,
        styles: services.phone.styles,
        isLoading: services.phone.loading.isLoading.value,
        failure: services.phone.loading.noteFailure.value,
        slots: services.phone.slots,
        requestedTab: services.requestedTab.value,
      }"
      :requested="services.focus.requested.value"
      :plex-path="services.focus.lastPath.value"
      @focus="services.focus.setLastPath"
      @vault-opened="onVaultOpened"
      @record="dictation.record"
      @open-link="openLink"
    >
      <template #plex="{ showFailure }">
        <PlexTab
          :kinds="services.phone.kinds.value"
          :styles="services.phone.styles"
          :path="services.focus.lastPath.value"
          :shown-path="services.focus.plexPath.value"
          :is-loading="services.phone.loading.isLoading.value"
          :failure="services.phone.loading.tabFailure.value"
          :watch="services.watchVault"
          :plugin-failure="services.focus.failure.value"
          @change="services.reportVaultChange"
          @plugin-failed="showFailure"
        />
      </template>
      <template #sync="{ stack, showFailure }">
        <SettingsScreen
          v-if="settingsApis"
          :apis="settingsApis"
          :stack="stack"
          @failure="showFailure"
        />
      </template>
    </HomeScreen>
    <ErrorScreen
      v-else-if="startError"
      :title="t('appStart.notStarted')"
      :text="startError"
      :action-label="t('common.tryAgain')"
      :is-busy="isStarting"
      data-testid="error"
      @act="retry"
    >
      <template #icon><Unplug /></template>
    </ErrorScreen>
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
</style>
