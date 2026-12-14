<script setup lang="ts">
/** The passphrase and its repeat, in the card that asks where the keys are kept; nothing is sent before they match. */
import { Button } from '@numen/ui'
import { useKeyFileChoice } from '../model/useKeyFileChoice'
import { WORDS as words } from '../words'
import PassphraseField from './PassphraseField.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ isBusy: boolean }>()

const emit = defineEmits<{ (e: 'submit', passphrase: string): void; (e: 'cancel'): void }>()

/* --------------------------------- State ---------------------------------- */
const { passphrase, confirmation, isComplete, isMismatch } = useKeyFileChoice()

/* -------------------------------- Handlers -------------------------------- */
function onSubmit(): void {
  if (isComplete.value) emit('submit', passphrase.value)
}
</script>

<template>
  <form class="key-file-form" @submit.prevent="onSubmit">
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
    <p v-if="isMismatch" role="alert" class="key-file-form__problem">{{ words.mismatch }}</p>
    <div class="key-file-form__actions">
      <Button type="button" variant="ghost" :disabled="isBusy" @click="emit('cancel')">
        {{ words.cancel }}
      </Button>
      <Button type="submit" variant="solid" :disabled="isBusy || !isComplete">
        {{ isBusy ? words.saving : words.continue }}
      </Button>
    </div>
  </form>
</template>

<style scoped>
.key-file-form {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  inline-size: 20rem;
  max-inline-size: 100%;
  text-align: start;
}

.key-file-form__actions {
  display: flex;
  justify-content: flex-end;
  gap: 0.5rem;
  margin-block-start: 0.25rem;
}

.key-file-form__problem {
  margin: 0;
  color: var(--numen-alarm);
  font-size: var(--numen-text-2);
}
</style>
