<script setup lang="ts">
/**
 * The passphrase that protects the key file, asked once the person chose to protect it: the passphrase
 * and its repeat; nothing is sent before they match.
 */
import { Button, Dialog } from '@numen/ui'
import { usePassphraseRepeat } from '../model/usePassphraseRepeat'
import { WORDS as words } from '../words'
import PassphraseField from './PassphraseField.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ problem: string; isBusy: boolean }>()

const emit = defineEmits<{
  (e: 'choose', mode: 'passphrase', passphrase: string): void
  (e: 'cancel'): void
}>()

/* --------------------------------- State ---------------------------------- */
const { passphrase, confirmation, isComplete, isMismatch } = usePassphraseRepeat()

/* -------------------------------- Handlers -------------------------------- */
function onSubmit(): void {
  if (isComplete.value) emit('choose', 'passphrase', passphrase.value)
}
</script>

<template>
  <Dialog
    is-form
    :label="words.startPassphrase"
    :close-label="words.closeDialog"
    :hint="words.startPassphraseText"
    @submit="onSubmit"
    @cancel="emit('cancel')"
  >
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
    <p v-if="isMismatch" role="alert" class="key-file-passphrase__problem">{{ words.mismatch }}</p>
    <p v-if="problem !== ''" role="alert" class="key-file-passphrase__problem">{{ problem }}</p>
    <template #actions>
      <Button type="button" variant="ghost" :disabled="isBusy" @click="emit('cancel')">
        {{ words.cancel }}
      </Button>
      <Button type="submit" variant="solid" :disabled="isBusy || !isComplete">
        {{ isBusy ? words.saving : words.continue }}
      </Button>
    </template>
  </Dialog>
</template>

<style scoped>
.key-file-passphrase__problem {
  margin: 0;
  color: var(--numen-alarm);
  font-size: var(--numen-text-2);
}
</style>
