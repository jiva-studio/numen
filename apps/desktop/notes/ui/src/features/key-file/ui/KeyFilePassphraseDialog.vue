<script setup lang="ts">
/**
 * The passphrase that protects the key file, asked once the person chose to protect it: the passphrase
 * and its repeat; nothing is sent before they match.
 */
import { Button, Dialog, FieldMessage } from '@numen/ui'
import { usePassphraseRepeat } from '../model/usePassphraseRepeat'
import { t } from '@/shared/lib/t'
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
    :label="t('keyFile.protect')"
    :close-label="t('common.close')"
    :hint="t('keyFile.protectText')"
    @submit="onSubmit"
    @cancel="emit('cancel')"
  >
    <PassphraseField
      :label="t('keyFile.passphrase')"
      :value="passphrase"
      :is-disabled="isBusy"
      @change="(value) => (passphrase = value)"
    />
    <PassphraseField
      :label="t('keyFile.repeatPassphrase')"
      :value="confirmation"
      :is-disabled="isBusy"
      :problem="isMismatch ? t('keyFile.mismatch') : ''"
      @change="(value) => (confirmation = value)"
    />
    <FieldMessage v-if="!isMismatch" :text="problem" is-error />
    <template #actions>
      <Button type="button" variant="ghost" :disabled="isBusy" @click="emit('cancel')">
        {{ t('common.cancel') }}
      </Button>
      <Button type="submit" variant="solid" :disabled="isBusy || !isComplete">
        {{ isBusy ? t('common.saving') : t('common.continue') }}
      </Button>
    </template>
  </Dialog>
</template>

