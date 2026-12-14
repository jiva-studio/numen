<script setup lang="ts">
/**
 * The card that asks where the keys are kept before any key is kept: a plain file, or a file protected
 * by a passphrase whose fields open in the card. The passphrase asks to be repeated; nothing is sent
 * before it matches.
 */
import { ref } from 'vue'
import { FileKey } from '@lucide/vue'
import { Button, EmptyBlock, IslandCard } from '@numen/ui'
import { useKeyFileChoice } from '../model/useKeyFileChoice'
import { WORDS as words } from '../words'
import PassphraseField from './PassphraseField.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ problem: string; isBusy: boolean }>()

const emit = defineEmits<{
  (e: 'choose', mode: 'passphrase' | 'plaintext', passphrase: string): void
}>()

/* --------------------------------- State ---------------------------------- */
const { passphrase, confirmation, isComplete, isMismatch } = useKeyFileChoice()
const isAsking = ref(false)

/* -------------------------------- Handlers -------------------------------- */
function onSubmit(): void {
  if (!isComplete.value) return
  emit('choose', 'passphrase', passphrase.value)
}

function onCancel(): void {
  passphrase.value = ''
  confirmation.value = ''
  isAsking.value = false
}
</script>

<template>
  <IslandCard :title="words.rowTitle">
    <EmptyBlock
      :icon="FileKey"
      :title="words.startTitle"
      :text="isAsking ? words.startPassphraseText : words.startText"
    >
      <div v-if="!isAsking" class="key-file-start__links">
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
      <form v-else class="key-file-start__form" @submit.prevent="onSubmit">
        <PassphraseField
          :label="words.passphraseField"
          :value="passphrase"
          :is-disabled="isBusy"
          @change="(value) => (passphrase = value)"
        />
        <PassphraseField
          :label="words.confirmField"
          :value="confirmation"
          :is-disabled="isBusy"
          :is-invalid="isMismatch"
          @change="(value) => (confirmation = value)"
        />
        <p v-if="isMismatch" role="alert" class="key-file-start__problem">{{ words.mismatch }}</p>
        <div class="key-file-start__actions">
          <Button type="button" variant="ghost" :disabled="isBusy" @click="onCancel">
            {{ words.cancel }}
          </Button>
          <Button type="submit" variant="solid" :disabled="isBusy || !isComplete">
            {{ isBusy ? words.saving : words.continue }}
          </Button>
        </div>
      </form>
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

.key-file-start__form {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  inline-size: 20rem;
  max-inline-size: 100%;
  text-align: start;
}

.key-file-start__actions {
  display: flex;
  justify-content: flex-end;
  gap: 0.5rem;
  margin-block-start: 0.25rem;
}

.key-file-start__problem {
  margin: 0;
  color: var(--numen-alarm);
  font-size: var(--numen-text-2);
}
</style>
