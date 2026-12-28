<script setup lang="ts">
/**
 * The question before a plan is bought or a license key is linked while the identity of this
 * device has no backup, with the two ways of the backup; or the failure to read the identity, with its page.
 */
import { useId } from 'vue'
import { Button, Dialog } from '@numen/ui'
import { t } from '../../lib/t'

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ problem?: string }>(), { problem: '' })

const emit = defineEmits<{
  (event: 'kit'): void
  (event: 'words'): void
  (event: 'identity'): void
  (event: 'cancel'): void
}>()

/* --------------------------------- State ---------------------------------- */
const textId = useId()
</script>

<template>
  <Dialog
    v-if="problem !== ''"
    role="alertdialog"
    :label="problem"
    :close-label="t('dialog.close')"
    @cancel="emit('cancel')"
  >
    <template #actions>
      <Button variant="ghost" @click="emit('cancel')">{{ t('dialog.cancel') }}</Button>
      <Button variant="solid" @click="emit('identity')">{{ t('backup.openIdentity') }}</Button>
    </template>
  </Dialog>
  <Dialog
    v-else
    :label="t('backup.title')"
    :close-label="t('dialog.close')"
    :described-by="textId"
    @cancel="emit('cancel')"
  >
    <p :id="textId" class="sync-dialog__text">{{ t('backup.text') }}</p>
    <template #actions>
      <Button variant="ghost" @click="emit('cancel')">{{ t('dialog.cancel') }}</Button>
      <Button variant="outline" @click="emit('kit')">{{ t('backup.downloadKit') }}</Button>
      <Button variant="solid" @click="emit('words')">{{ t('backup.checkWords') }}</Button>
    </template>
  </Dialog>
</template>
