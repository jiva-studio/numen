<script setup lang="ts">
/** The application: one page, showing the vault the core opened and the files of its whole tree. */
import { IonApp } from '@ionic/vue'
import { FileTreePage } from '@/pages/file-tree'
import { NoteSheet } from '@/pages/note-sheet'
import { VaultPage } from '@/pages/vault'
</script>

<template>
  <IonApp>
    <VaultPage>
      <template #tree="{ open }">
        <FileTreePage @open="open" />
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
  </IonApp>
</template>
