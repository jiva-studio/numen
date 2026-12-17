<script setup lang="ts">
/**
 * The recovery words the phone keeps: "Recovery words not saved" until the person marks them saved, and "Show
 * recovery words", which emits `show`. While the words are shown they come with the share sheet, the clipboard and
 * "Done", which emits `finish` with whether the person ticked that the words are saved.
 */
import { Button } from '@numen/ui'
import { RecoveryWordsSheet } from '@/entities/identity'
import type { RecoveryWordsState } from '@/shared/api/recoveryWords'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ state: RecoveryWordsState; shown: readonly string[] }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ show: []; share: []; copy: []; finish: [isSaved: boolean] }>()
</script>

<template>
  <section v-if="state.isKept" class="recovery-words">
    <h2 class="recovery-words__title">{{ WORDS.title }}</h2>
    <div v-if="!state.isSaved" class="recovery-words__warning" data-testid="words-not-saved">
      {{ WORDS.notSaved }}
    </div>
    <p class="recovery-words__hint">{{ state.isSaved ? WORDS.keptHint : WORDS.notSavedHint }}</p>
    <RecoveryWordsSheet
      v-if="shown.length > 0"
      :words="shown"
      :action="WORDS.done"
      :is-busy="false"
      @share="emit('share')"
      @copy="emit('copy')"
      @finish="(isSaved: boolean) => emit('finish', isSaved)"
    />
    <Button
      v-else
      class="recovery-words__show"
      variant="outline"
      data-testid="show-words"
      @click="emit('show')"
    >
      {{ WORDS.show }}
    </Button>
  </section>
</template>

<style scoped>
.recovery-words {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.recovery-words__title {
  margin: 0;
  font-size: 1.0625rem;
  font-weight: var(--numen-weight-semibold);
}

.recovery-words__warning {
  padding: 0.75rem 1rem;
  border-radius: var(--numen-radius);
  background: var(--numen-caution-bg);
  color: var(--numen-caution-fg);
  font-weight: var(--numen-weight-medium);
}

.recovery-words__hint {
  margin: 0;
  color: var(--numen-hushed);
  line-height: var(--numen-line-height-relaxed);
}

.recovery-words__show {
  inline-size: 100%;
  min-block-size: 3rem;
}
</style>
