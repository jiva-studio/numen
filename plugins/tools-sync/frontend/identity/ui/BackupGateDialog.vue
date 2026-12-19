<script setup lang="ts">
/**
 * The question before Numen Sync starts, a plan is bought or a license key is linked while the identity of this
 * device has no backup, with the two ways of the backup; or the failure to read the identity, with its page.
 */
import { useId } from 'vue'
import { Button, Dialog } from '@numen/ui'
import { WORDS as words } from '../../words'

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
    :close-label="words.closeDialog"
    @cancel="emit('cancel')"
  >
    <template #actions>
      <Button variant="ghost" @click="emit('cancel')">{{ words.cancel }}</Button>
      <Button variant="solid" @click="emit('identity')">{{ words.openIdentity }}</Button>
    </template>
  </Dialog>
  <Dialog
    v-else
    :label="words.backupFirstTitle"
    :close-label="words.closeDialog"
    :described-by="textId"
    @cancel="emit('cancel')"
  >
    <p :id="textId" class="sync-dialog__text">{{ words.backupFirstText }}</p>
    <template #actions>
      <Button variant="ghost" @click="emit('cancel')">{{ words.cancel }}</Button>
      <Button variant="outline" @click="emit('kit')">{{ words.backupDownloadKit }}</Button>
      <Button variant="solid" @click="emit('words')">{{ words.backupCheckWords }}</Button>
    </template>
  </Dialog>
</template>
