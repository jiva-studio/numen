<script setup lang="ts">
/** The question asked at the start when the keys are in a file protected by a passphrase. */
import { ref } from 'vue'
import { Button, Dialog } from '@numen/ui'
import { t } from '@/shared/lib/t'
import PassphraseField from './PassphraseField.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ problem: string; isBusy: boolean }>()

const emit = defineEmits<{
  (e: 'unlock', passphrase: string): void
  (e: 'cancel'): void
}>()

/* --------------------------------- State ---------------------------------- */
const passphrase = ref('')

/* -------------------------------- Handlers -------------------------------- */
function onSubmit(): void {
  if (passphrase.value !== '') emit('unlock', passphrase.value)
}
</script>

<template>
  <Dialog
    is-form
    :label="t('keyFile.unlockTitle')"
    :close-label="t('common.close')"
    :hint="t('keyFile.unlockHint')"
    @submit="onSubmit"
    @cancel="emit('cancel')"
  >
    <PassphraseField
      :label="t('keyFile.passphrase')"
      :value="passphrase"
      :is-disabled="isBusy"
      :problem="problem"
      @change="(value) => (passphrase = value)"
    />
    <template #actions>
      <Button type="button" variant="ghost" :disabled="isBusy" @click="emit('cancel')">
        {{ t('keyFile.notNow') }}
      </Button>
      <Button type="submit" variant="solid" :disabled="isBusy || passphrase === ''">
        {{ isBusy ? t('keyFile.unlocking') : t('keyFile.unlock') }}
      </Button>
    </template>
  </Dialog>
</template>

