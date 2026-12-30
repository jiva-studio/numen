<script setup lang="ts">
/**
 * A question over the tab that is answered with one of two buttons, with a title and a text, or with what the
 * default slot draws in place of the text. Focus starts on the cancel button; Escape, a press on the backdrop and
 * the cancel button all emit `cancel`, and Tab stays in the dialog. Given `secondaryText`, a third button at the start
 * of the row of a wider dialog emits `secondary` and answers nothing: the question stays open.
 */
import { onMounted, useId, useTemplateRef } from 'vue'
import { Button } from '../button'
import { Dialog } from '../dialog'
import type { ConfirmDialogProps } from './ConfirmDialog.types'

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<ConfirmDialogProps>(), { text: '', tone: 'default', secondaryText: '' })

const emit = defineEmits<{
  (e: 'confirm'): void
  (e: 'cancel'): void
  (e: 'secondary'): void
}>()

/* ---------------------------------- State --------------------------------- */
const textId = useId()
const cancel = useTemplateRef<InstanceType<typeof Button>>('cancel')

/* ---------------------------------- Hooks --------------------------------- */
onMounted(() => {
  const element = cancel.value?.$el
  if (element instanceof HTMLElement) element.focus()
})
</script>

<template>
  <Dialog
    role="alertdialog"
    :label="label"
    :close-label="closeLabel"
    :tone="tone"
    :described-by="textId"
    :size="secondaryText ? 'lg' : 'md'"
    @cancel="emit('cancel')"
  >
    <div :id="textId" class="confirm-dialog__text">
      <slot>{{ text }}</slot>
    </div>
    <template #actions>
      <Button
        v-if="secondaryText"
        class="confirm-dialog__secondary"
        variant="ghost"
        @click="emit('secondary')"
      >
        {{ secondaryText }}
      </Button>
      <Button ref="cancel" variant="ghost" @click="emit('cancel')">{{ cancelText }}</Button>
      <Button :variant="tone === 'danger' ? 'danger' : 'solid'" @click="emit('confirm')">
        {{ confirmText }}
      </Button>
    </template>
  </Dialog>
</template>

<style scoped>
.confirm-dialog__secondary {
  margin-inline-end: auto;
}
</style>
