<script setup lang="ts">
/**
 * The vault the core opened, and the note it opens on.
 *
 * Opens the vault's opening note once the note client is ready. Closing the note leaves a row
 * naming it, and tapping the row opens it again. A vault with no opening note shows no row.
 * The `note` slot draws the note with its path, editor and `close` handler. The `tree` slot
 * draws the files of the vault with `open`, which opens the note at a path. The action "Numen Sync"
 * at the top emits `open-sync`.
 */
import { computed } from 'vue'
import {
  IonButton,
  IonContent,
  IonHeader,
  IonItem,
  IonList,
  IonPage,
  IonProgressBar,
  IonToast,
  IonToolbar,
} from '@ionic/vue'
import type { NoteApi } from '@/entities/note'
import { useVault } from '../model/useVault'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{
    notes: NoteApi | null
    isStarting?: boolean
    startError?: string
  }>(),
  {
    isStarting: false,
    startError: '',
  },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'clear-start-error': []; 'open-sync': [] }>()

/* --------------------------------- State ---------------------------------- */
const ERROR_TOAST_DURATION_MS = 6000
const { errorMessage, openingPath, editingPath, editor } = useVault(() => props.notes)
const displayedError = computed(() => props.startError || errorMessage.value)

/* -------------------------------- Handlers -------------------------------- */
function onOpenNote(path: string): void {
  editingPath.value = path
}

function onCloseNote(): void {
  editingPath.value = null
}

function onDismissError(): void {
  errorMessage.value = ''
  emit('clear-start-error')
}
</script>

<template>
  <IonPage>
    <IonHeader>
      <IonToolbar>
        <IonButton slot="end" fill="clear" data-testid="open-sync" @click="emit('open-sync')">
          {{ WORDS.openSync }}
        </IonButton>
      </IonToolbar>
    </IonHeader>
    <IonContent>
      <IonProgressBar v-if="isStarting" type="indeterminate" />
      <IonList v-if="notes && openingPath">
        <IonItem button data-testid="note" @click="onOpenNote(openingPath)">
          {{ openingPath }}
        </IonItem>
      </IonList>
      <slot v-if="notes" name="tree" :open="onOpenNote" />
      <IonToast
        :is-open="!!displayedError"
        :message="displayedError"
        color="danger"
        :duration="ERROR_TOAST_DURATION_MS"
        data-testid="error"
        @did-dismiss="onDismissError"
      />
    </IonContent>
  </IonPage>
  <!-- The note is put under the body: an editor keeps whichever root it was
       built in, and every wrapper of the framework has one of its own. -->
  <Teleport to="body">
    <slot
      v-if="editingPath && editor"
      name="note"
      :path="editingPath"
      :editor="editor"
      :close="onCloseNote"
    />
  </Teleport>
</template>
