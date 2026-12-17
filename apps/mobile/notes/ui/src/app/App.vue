<script setup lang="ts">
/**
 * The application: starts the core once and hands its clients to the vault page and its Notes, Plex and Files tabs.
 * Numen Sync opens over the vault in a modal at the root, and its screen is dropped, with any recovery words on it,
 * when the modal closes. The vaults of the phone open in another modal; once the core opened another vault the
 * vault page is drawn again for it, so every tab asks for the new vault. While a vault opens the modal stays open.
 */
import { nextTick, ref } from 'vue'
import { IonApp, IonModal } from '@ionic/vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { Vault } from '@/entities/vault'
import { useAppStart } from '@/features/app-start'
import { FileTreePage } from '@/pages/file-tree'
import { NoteSheet } from '@/pages/note-sheet'
import { NotesTab } from '@/pages/notes'
import { PlexTab } from '@/pages/plex'
import { SyncPage } from '@/pages/sync'
import { VaultPage } from '@/pages/vault'
import { VaultsPage } from '@/pages/vaults'
import { startMobileApp } from './startMobileApp'

/* --------------------------------- State ---------------------------------- */
const {
  value: services,
  errorMessage: startError,
  isStarting,
  clearError: clearStartError,
} = useAppStart(startMobileApp)
const isSyncOpen = ref(false)
const isVaultsOpen = ref(false)
const isVaultSwitching = ref(false)

/* -------------------------------- Handlers -------------------------------- */
function onVaultOpened(vault: Vault): void {
  if (!services.value) return
  services.value.focus.clear()
  services.value.openVault.value = vault
  isVaultSwitching.value = false
  // The modal takes the dismissal only once it may be dismissed again.
  runInBackground(
    nextTick(() => {
      isVaultsOpen.value = false
    }),
    reportFailure,
  )
}
</script>

<template>
  <IonApp>
    <VaultPage
      :key="services?.openVault.value.id ?? ''"
      :notes="services?.notes ?? null"
      :vault-name="services?.openVault.value.name ?? ''"
      :is-starting="isStarting"
      :start-error="startError"
      :requested="services?.focus.requested.value ?? null"
      @clear-start-error="clearStartError"
      @open-sync="isSyncOpen = true"
      @open-vaults="isVaultsOpen = true"
      @focus="services?.focus.setLastPath($event)"
    >
      <template #notes="{ open }">
        <NotesTab
          v-if="services"
          :list-notes="services.listNotes"
          :watch="services.watchVault"
          @open="open"
        />
      </template>
      <template #plex="{ lastPath }">
        <PlexTab
          v-if="services"
          :kinds="services.phone.kinds.value"
          :styles="services.phone.styles"
          :path="lastPath"
          :watch="services.watchVault"
          :error-message="services.focus.errorMessage.value"
          @change="services.phone.emitVaultChange"
        />
      </template>
      <template #files="{ open }">
        <FileTreePage v-if="services" :files="services.files" @open="open" />
      </template>
      <template #note="{ path, editor, close }">
        <NoteSheet
          :path="path"
          :prose="editor.prose.value"
          :is-reading="editor.isReading.value"
          @change="editor.setProse"
          @keep="editor.save"
          @close="close"
        />
      </template>
    </VaultPage>
    <IonModal :is-open="isSyncOpen" @did-dismiss="isSyncOpen = false">
      <SyncPage
        v-if="services && isSyncOpen"
        :identity="services.identity"
        :sync="services.sync"
        :words="services.words"
        @close="isSyncOpen = false"
      />
    </IonModal>
    <IonModal :is-open="isVaultsOpen" :can-dismiss="!isVaultSwitching" @did-dismiss="isVaultsOpen = false">
      <VaultsPage
        v-if="services && isVaultsOpen"
        :vaults="services.vaults"
        :open-id="services.openVault.value.id"
        @opened="onVaultOpened"
        @busy="isVaultSwitching = $event"
        @close="isVaultsOpen = false"
      />
    </IonModal>
  </IonApp>
</template>
