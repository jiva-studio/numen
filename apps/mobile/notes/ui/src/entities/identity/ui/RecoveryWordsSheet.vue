<script setup lang="ts">
/**
 * The recovery words with the ways to take them off the phone: "Save" opens the share sheet, "Copy" puts them on the
 * clipboard. The person ticks "I saved the words" and goes on with the action button, which emits `finish` with the
 * tick.
 */
import { ref } from 'vue'
import { Button } from '@numen/ui'
import { WORDS } from '../words'
import RecoveryWordList from './RecoveryWordList.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ words: readonly string[]; action: string; isBusy: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ share: []; copy: []; finish: [isSaved: boolean] }>()

/* --------------------------------- State ---------------------------------- */
const isSaved = ref(false)

/* -------------------------------- Handlers -------------------------------- */
function onSavedChange(event: Event): void {
  if (event.target instanceof HTMLInputElement) isSaved.value = event.target.checked
}
</script>

<template>
  <section class="words-sheet">
    <p class="words-sheet__hint">{{ WORDS.wordsHint }}</p>
    <RecoveryWordList :words="words" />
    <div class="words-sheet__actions">
      <Button
        class="words-sheet__action"
        variant="outline"
        data-testid="save-words"
        @click="emit('share')"
      >
        {{ WORDS.share }}
      </Button>
      <Button
        class="words-sheet__action"
        variant="outline"
        data-testid="copy-words"
        @click="emit('copy')"
      >
        {{ WORDS.copy }}
      </Button>
    </div>
    <p class="words-sheet__caution">{{ WORDS.nobodyRecovers }}</p>
    <label class="words-sheet__check">
      <input type="checkbox" :checked="isSaved" data-testid="words-saved" @change="onSavedChange" />
      <span>{{ WORDS.wordsSaved }}</span>
    </label>
    <Button
      class="words-sheet__action"
      :disabled="isBusy"
      data-testid="continue"
      @click="emit('finish', isSaved)"
    >
      {{ action }}
    </Button>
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
  color: var(--numen-hushed);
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

.words-sheet__action {
  inline-size: 100%;
  min-block-size: 3rem;
}

.words-sheet__check {
  display: flex;
  gap: 0.75rem;
  align-items: center;
  min-block-size: 3rem;
}

.words-sheet__check input {
  inline-size: 1.25rem;
  block-size: 1.25rem;
  accent-color: var(--numen-accent);
}
</style>
