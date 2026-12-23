<script setup lang="ts">
/** A microphone to the left of the button at the end of a message field: as large as it, without a ground. */
import { Mic } from '@lucide/vue'
import { FloatingButton } from '@/shared/ui/floating-button'
import type { HoldPress } from '../../model/useHoldPress'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ label: string; press: HoldPress }>()
</script>

<template>
  <FloatingButton
    class="numen dictate-more-button"
    :label="label"
    @pointerdown="press.onPointerDown"
    @click="press.onClick"
    @contextmenu.prevent
  >
    <Mic :size="24" aria-hidden="true" />
  </FloatingButton>
</template>

<style scoped>
.dictate-more-button.dictate-more-button {
  position: absolute;
  inset-block-end: 0;
  inset-inline-end: 2.75rem;
  border-color: transparent;
  background: transparent;
  box-shadow: none;
  -webkit-backdrop-filter: none;
  backdrop-filter: none;
  pointer-events: auto;
  touch-action: none;
  user-select: none;
  -webkit-user-select: none;
  -webkit-touch-callout: none;
  transform: scale(0.714);
}
</style>
