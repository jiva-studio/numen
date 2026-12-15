<script setup lang="ts">
/**
 * The recovery words with the ways to take them off the phone: "Save" opens the share sheet, "Copy" puts them on the
 * clipboard. The person ticks "I saved the words" and goes on with the action button, which emits `finish` with the
 * tick.
 */
import { ref } from 'vue'
import { IonButton, IonCheckbox, type CheckboxCustomEvent } from '@ionic/vue'
import { WORDS } from '../words'
import RecoveryWordList from './RecoveryWordList.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ words: readonly string[]; action: string; isBusy: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ share: []; copy: []; finish: [isSaved: boolean] }>()

/* --------------------------------- State ---------------------------------- */
const isSaved = ref(false)

/* -------------------------------- Handlers -------------------------------- */
function onSavedChange(event: CheckboxCustomEvent): void {
  isSaved.value = event.detail.checked
}
</script>

<template>
  <section class="words-sheet">
    <p class="words-sheet__hint">{{ WORDS.wordsHint }}</p>
    <RecoveryWordList :words="words" />
    <div class="words-sheet__actions">
      <IonButton fill="outline" expand="block" data-testid="save-words" @click="emit('share')">
        {{ WORDS.share }}
      </IonButton>
      <IonButton fill="outline" expand="block" data-testid="copy-words" @click="emit('copy')">
        {{ WORDS.copy }}
      </IonButton>
    </div>
    <p class="words-sheet__caution">{{ WORDS.nobodyRecovers }}</p>
    <IonCheckbox
      class="words-sheet__check"
      label-placement="end"
      justify="start"
      :checked="isSaved"
      data-testid="words-saved"
      @ion-change="onSavedChange"
      >{{ WORDS.wordsSaved }}</IonCheckbox
    >
    <IonButton expand="block" :disabled="isBusy" data-testid="continue" @click="emit('finish', isSaved)">
      {{ action }}
    </IonButton>
  </section>
</template>

<style scoped>
.words-sheet {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.words-sheet__hint,
.words-sheet__caution {
  margin: 0;
  color: var(--numen-text-2);
  line-height: var(--numen-line-height-relaxed);
}

.words-sheet__caution {
  font-size: 0.875rem;
}

.words-sheet__actions {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 0.75rem;
}

.words-sheet__actions ion-button {
  margin: 0;
  min-block-size: 3rem;
}

.words-sheet__check {
  min-block-size: 3rem;
}
</style>
