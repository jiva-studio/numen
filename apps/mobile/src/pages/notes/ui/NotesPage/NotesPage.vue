<script setup lang="ts">
/**
 * The notes of the vault, one row each by its title, with the folder of a note that is not in the root. A tapped row
 * emits `open` with the path of its note.
 */
import { IonItem, IonLabel, IonList, IonNote } from '@ionic/vue'
import type { NoteRow } from '@/entities/note'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ rows: readonly NoteRow[] }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string] }>()
</script>

<template>
  <IonList v-if="rows.length > 0" data-testid="note-list">
    <IonItem
      v-for="row in rows"
      :key="row.path"
      button
      data-testid="note-row"
      :data-path="row.path"
      @click="emit('open', row.path)"
    >
      <IonLabel>
        {{ row.title }}
        <IonNote v-if="row.folder" class="ion-text-wrap">{{ row.folder }}</IonNote>
      </IonLabel>
    </IonItem>
  </IonList>
  <p v-else class="ion-padding" data-testid="notes-empty">{{ WORDS.empty }}</p>
</template>
