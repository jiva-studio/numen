<script setup lang="ts">
/**
 * The dialog "Get a vault from the cloud": the vault of the identity to get and the vault of this device that
 * receives it. When notes of the two differ, it asks once more before it connects them.
 */
import { computed, ref, useId } from 'vue'
import { Button, Dialog, Select } from '@numen/ui'
import type { RemoteVault, Vault } from '../api/vaults'
import { getChoice } from '../lib/choice'
import { t } from '../../lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  cloudVaults: readonly RemoteVault[]
  freeVaults: readonly Vault[]
  question: string
  problem?: string
  remoteId?: string | undefined
}>()

const emit = defineEmits<{
  (event: 'choose', vaultId: string, remoteId: string): void
  (event: 'confirm'): void
  (event: 'back'): void
  (event: 'cancel'): void
}>()

/* --------------------------------- State ---------------------------------- */
const pickedRemote = ref(props.remoteId ?? '')
const pickedVault = ref('')
const remoteId = computed({
  get: () => {
    const offered = props.cloudVaults.map((one) => one.remoteId)
    if (props.remoteId && !offered.includes(pickedRemote.value)) return ''
    return getChoice(pickedRemote.value, offered)
  },
  set: (next: string) => (pickedRemote.value = next),
})
const vaultId = computed({
  get: () =>
    getChoice(
      pickedVault.value,
      props.freeVaults.map((one) => one.id),
    ),
  set: (next: string) => (pickedVault.value = next),
})
const cloudLabelId = useId()
const deviceLabelId = useId()
const cloudChoices = computed(() =>
  props.cloudVaults.map((one) => ({ id: one.remoteId, text: one.name })),
)
const deviceChoices = computed(() =>
  props.freeVaults.map((one) => ({ id: one.id, text: one.name })),
)
const isAsking = computed(() => props.question !== '')
const canChoose = computed(() => remoteId.value !== '' && vaultId.value !== '')

/* -------------------------------- Handlers -------------------------------- */
function onSubmit(): void {
  if (isAsking.value) emit('confirm')
  else if (canChoose.value) emit('choose', vaultId.value, remoteId.value)
}

function onSecondary(): void {
  if (isAsking.value) emit('back')
  else emit('cancel')
}
</script>

<template>
  <Dialog
    is-form
    :label="t('cloud.title')"
    :close-label="t('dialog.close')"
    :hint="isAsking ? '' : t('cloud.text')"
    :step="isAsking ? 'ask' : 'choose'"
    @submit="onSubmit"
    @cancel="emit('cancel')"
  >
    <p v-if="isAsking" class="sync-dialog__text" role="status">{{ question }}</p>
    <template v-else>
      <div class="sync-field">
        <span :id="cloudLabelId" class="sync-field__label">{{ t('cloud.cloudVault') }}</span>
        <Select
          v-model="remoteId"
          :choices="cloudChoices"
          :name="t('cloud.cloudVault')"
          :search-name="t('cloud.cloudVault')"
          :empty-text="t('cloud.noChoices')"
          :aria-labelledby="cloudLabelId"
          is-searchable
        />
      </div>
      <div class="sync-field">
        <span :id="deviceLabelId" class="sync-field__label">{{ t('cloud.deviceVault') }}</span>
        <Select
          v-model="vaultId"
          :choices="deviceChoices"
          :name="t('cloud.deviceVault')"
          :search-name="t('cloud.deviceVault')"
          :empty-text="t('cloud.noChoices')"
          :aria-labelledby="deviceLabelId"
          :is-disabled="freeVaults.length === 0"
          is-searchable
        />
      </div>
      <p v-if="freeVaults.length === 0" class="sync-dialog__text" role="status">
        {{ t('cloud.noDeviceVault') }}
      </p>
    </template>
    <p v-if="problem" class="sync-dialog__text sync-dialog__text--alarm" role="alert">
      {{ problem }}
    </p>
    <template #actions>
      <Button type="button" variant="ghost" @click="onSecondary">{{ t('dialog.cancel') }}</Button>
      <Button type="submit" :disabled="!isAsking && !canChoose">{{ t('cloud.get') }}</Button>
    </template>
  </Dialog>
</template>
