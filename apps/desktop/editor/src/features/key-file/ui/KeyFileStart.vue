<script setup lang="ts">
/**
 * The card that asks where the keys are kept before any key is kept: a plain file, or a file protected
 * by a passphrase whose fields open in the card.
 */
import { ref } from 'vue'
import { FileKey } from '@lucide/vue'
import { EmptyBlock, IslandCard } from '@numen/ui'
import { WORDS as words } from '../words'
import KeyFilePassphraseForm from './KeyFilePassphraseForm.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ problem: string; isBusy: boolean }>()

const emit = defineEmits<{
  (e: 'choose', mode: 'passphrase' | 'plaintext', passphrase: string): void
}>()

/* --------------------------------- State ---------------------------------- */
const isAsking = ref(false)
</script>

<template>
  <IslandCard :title="words.rowTitle">
    <EmptyBlock
      :icon="FileKey"
      :title="words.startTitle"
      :text="isAsking ? words.startPassphraseText : words.startText"
    >
      <KeyFilePassphraseForm
        v-if="isAsking"
        :is-busy="isBusy"
        @submit="(passphrase) => emit('choose', 'passphrase', passphrase)"
        @cancel="isAsking = false"
      />
      <div v-else class="key-file-start__links">
        <button
          type="button"
          class="key-file-start__link"
          :disabled="isBusy"
          @click="emit('choose', 'plaintext', '')"
        >
          {{ words.startPlaintext }}
        </button>
        <span class="key-file-start__dot" aria-hidden="true">·</span>
        <button
          type="button"
          class="key-file-start__link"
          :disabled="isBusy"
          @click="isAsking = true"
        >
          {{ words.startPassphrase }}
        </button>
      </div>
      <p v-if="problem !== ''" role="alert" class="key-file-start__problem">{{ problem }}</p>
    </EmptyBlock>
  </IslandCard>
</template>

<style scoped>
.key-file-start__links {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: var(--numen-inset);
}

.key-file-start__link {
  padding: 0;
  border: 0;
  background: none;
  color: var(--numen-accent);
  font: inherit;
  font-weight: var(--numen-weight-medium);
  cursor: pointer;
}

.key-file-start__link:hover,
.key-file-start__link:focus-visible {
  outline: none;
  text-decoration: underline;
  text-underline-offset: 0.2em;
}

.key-file-start__link:disabled {
  cursor: default;
  opacity: 0.5;
  text-decoration: none;
}

.key-file-start__dot {
  color: var(--numen-hushed);
}

.key-file-start__problem {
  margin: 0;
  margin-block-start: 0.5rem;
  color: var(--numen-alarm);
  font-size: var(--numen-text-2);
}
</style>
