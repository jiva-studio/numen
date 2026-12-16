<script setup lang="ts">
/**
 * The Notes tab: the notes of the vault from `listNotes`, listed again whenever `watch` reports a change. A tapped
 * row emits `open` with the path of its note.
 */
import { IonProgressBar } from '@ionic/vue'
import type { NoteRow } from '@/entities/note'
import type { WatchVaultChanges } from '@/entities/vault'
import { useNoteList } from '../../model/useNoteList'
import NotesPage from '../NotesPage/NotesPage.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  listNotes: () => Promise<readonly NoteRow[]>
  watch: WatchVaultChanges
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string] }>()

/* --------------------------------- State ---------------------------------- */
const { rows, errorMessage, isLoading } = useNoteList(props.listNotes, props.watch)
</script>

<template>
  <IonProgressBar v-if="isLoading" type="indeterminate" />
  <p v-if="errorMessage" role="alert" class="ion-padding">{{ errorMessage }}</p>
  <NotesPage v-else-if="!isLoading" :rows="rows" @open="emit('open', $event)" />
</template>
