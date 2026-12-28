<script setup lang="ts">
/**
 * The question before a vault stops syncing or a received folder is left: the files stay on this device either way.
 * A synced vault also asks whether its copy in the cloud stays or is deleted.
 */
import { onMounted, useId, useTemplateRef } from 'vue'
import { Button, ConfirmDialog, Dialog } from '@numen/ui'
import { t } from '../../lib/t'

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ kind: 'stop' | 'leave'; name?: string }>(), { name: '' })

const emit = defineEmits<{
  (event: 'confirm', deleteCloudCopy: boolean): void
  (event: 'cancel'): void
}>()

/* --------------------------------- State ---------------------------------- */
const textId = useId()
const cancel = useTemplateRef<InstanceType<typeof Button>>('cancel')

/* --------------------------------- Hooks ---------------------------------- */
onMounted(() => {
  const element = cancel.value?.$el
  if (element instanceof HTMLElement) element.focus()
})
</script>

<template>
  <Dialog
    v-if="kind === 'stop'"
    role="alertdialog"
    :label="t('stop.question', { name })"
    :close-label="t('dialog.close')"
    :described-by="textId"
    @cancel="emit('cancel')"
  >
    <p :id="textId" class="sync-dialog__text">{{ t('stop.text') }}</p>
    <template #actions>
      <Button class="sync-dialog__leading" variant="danger" @click="emit('confirm', true)">
        {{ t('stop.deleteCloudCopy') }}
      </Button>
      <Button ref="cancel" variant="ghost" @click="emit('cancel')">{{ t('dialog.cancel') }}</Button>
      <Button variant="solid" @click="emit('confirm', false)">{{ t('stop.keepCloudCopy') }}</Button>
    </template>
  </Dialog>
  <ConfirmDialog
    v-else
    :label="t('leave.title')"
    :close-label="t('dialog.close')"
    :text="t('leave.text')"
    :confirm-text="t('leave.action')"
    :cancel-text="t('dialog.cancel')"
    @confirm="emit('confirm', false)"
    @cancel="emit('cancel')"
  />
</template>
