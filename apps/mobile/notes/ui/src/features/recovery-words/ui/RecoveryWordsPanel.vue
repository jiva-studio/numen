<script setup lang="ts">
/**
 * The backup of the identity of the phone. While it is not made: "Back up your identity", which stays until it is,
 * with "Check the words" (emits `check`) and "Show recovery words" (emits `show`). The words come with the share sheet,
 * the clipboard and the action that ends them (emits `finish`): "I wrote the words down" before the check, "Done"
 * otherwise. The check asks for three of the words. Once the backup is made nothing is drawn.
 */
import { computed } from 'vue'
import { Button } from '@numen/ui'
import { RecoveryWordsSheet } from '@/entities/identity'
import { WORDS } from '../words'
import WordsCheck from './WordsCheck.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  isBackedUp: boolean
  step: 'hidden' | 'words' | 'check'
  purpose: 'show' | 'check'
  shown: readonly string[]
  positions: readonly number[]
  entered: Readonly<Record<number, string>>
  wrong: readonly number[]
  isBusy: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  check: []
  show: []
  share: []
  copy: []
  finish: []
  back: []
  confirm: []
  'set-entered': [position: number, word: string]
}>()

/* --------------------------------- State ---------------------------------- */
const isDrawn = computed(() => !props.isBackedUp || props.step !== 'hidden')
const action = computed(() => (props.purpose === 'check' ? WORDS.written : WORDS.done))
</script>

<template>
  <section v-if="isDrawn" class="recovery-words">
    <div v-if="step === 'hidden'" class="recovery-words__reminder" data-testid="backup-reminder">
      <h2 class="recovery-words__title">{{ WORDS.backupTitle }}</h2>
      <p class="recovery-words__text">{{ WORDS.backupText }}</p>
      <Button class="recovery-words__action" data-testid="check-words" @click="emit('check')">
        {{ WORDS.check }}
      </Button>
      <Button
        class="recovery-words__action"
        variant="outline"
        data-testid="show-words"
        @click="emit('show')"
      >
        {{ WORDS.show }}
      </Button>
    </div>
    <RecoveryWordsSheet
      v-else-if="step === 'words'"
      :words="shown"
      :action="action"
      :is-busy="isBusy"
      @share="emit('share')"
      @copy="emit('copy')"
      @finish="emit('finish')"
    />
    <WordsCheck
      v-else
      :positions="positions"
      :entered="entered"
      :wrong="wrong"
      :is-busy="isBusy"
      @set-entered="(position: number, word: string) => emit('set-entered', position, word)"
      @back="emit('back')"
      @confirm="emit('confirm')"
    />
  </section>
</template>

<style scoped>
.recovery-words__reminder {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  padding: 1rem;
  border-radius: var(--numen-radius);
  background: var(--numen-caution-bg);
  color: var(--numen-caution-fg);
}

.recovery-words__title {
  margin: 0;
  font-size: 1.0625rem;
  font-weight: var(--numen-weight-semibold);
}

.recovery-words__text {
  margin: 0;
  line-height: var(--numen-line-height-relaxed);
}

.recovery-words__action {
  inline-size: 100%;
  min-block-size: 3rem;
}
</style>
