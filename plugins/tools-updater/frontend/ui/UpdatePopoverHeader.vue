<script setup lang="ts">
/**
 * Header of the update popover with title and close button.
 */
import { Button, Tooltip, useTooltip } from '@numen/ui'
import { t } from '../lib/t'

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'close'): void
}>()

/* --------------------------------- State ---------------------------------- */
const closeTip = useTooltip()

/* -------------------------------- Handlers -------------------------------- */
function onClose() {
  emit('close')
}
</script>

<template>
  <header class="update-popover__header">
    <span class="update-popover__title">{{ t('update.title') }}</span>
    <Button
      variant="ghost"
      size="icon-small"
      class="update-popover__close-btn"
      :aria-label="t('update.close')"
      :aria-describedby="closeTip.describedBy.value"
      @mouseenter="closeTip.open"
      @mouseleave="closeTip.close"
      @focus="closeTip.open"
      @blur="closeTip.close"
      @click="onClose"
    >
      <svg viewBox="0 0 12 12" width="12" height="12" aria-hidden="true">
        <path d="M2 2l8 8M10 2l-8 8" stroke="currentColor" stroke-width="1.5" fill="none" />
      </svg>
    </Button>
    <Teleport to="body">
      <Tooltip v-if="closeTip.at.value" :id="closeTip.id" :at="closeTip.at.value">
        {{ t('update.close') }}
      </Tooltip>
    </Teleport>
  </header>
</template>
