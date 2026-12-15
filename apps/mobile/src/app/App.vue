<script setup lang="ts">
/**
 * The application: starts the core once and hands its clients to the vault and file tree pages. Numen Sync opens over
 * the vault in a modal at the root, and its screen is dropped, with any recovery words on it, when the modal closes.
 */
import { ref } from 'vue'
import { IonApp, IonModal } from '@ionic/vue'
import { useAppStart } from '@/features/app-start'
import { FileTreePage } from '@/pages/file-tree'
import { NoteSheet } from '@/pages/note-sheet'
import { SyncPage } from '@/pages/sync'
import { VaultPage } from '@/pages/vault'
import { startMobileApp } from './startMobileApp'

/* --------------------------------- State ---------------------------------- */
const {
  value: services,
  errorMessage: startError,
  isStarting,
  clearError: clearStartError,
} = useAppStart(startMobileApp)
const isSyncOpen = ref(false)
</script>

<template>
  <IonApp>
    <VaultPage
      :notes="services?.notes ?? null"
      :is-starting="isStarting"
      :start-error="startError"
      @clear-start-error="clearStartError"
      @open-sync="isSyncOpen = true"
    >
      <template #tree="{ open }">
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
  </IonApp>
</template>
