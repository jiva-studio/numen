<script setup lang="ts">
/**
 * The button at the start of a message field: the one of the slot when the field is led by it, or Back, which closes
 * the field. It fades in and out.
 */
import FieldBack from './FieldBack.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ isLed: boolean; hasBack: boolean; label: string; isDisabled: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: [] }>()
</script>

<template>
  <Transition name="field-lead" @before-leave="$event.toggleAttribute('inert', true)">
    <div v-if="isLed" class="field-lead"><slot /></div>
    <FieldBack
      v-else-if="hasBack"
      class="field-lead"
      :label="label"
      :disabled="isDisabled"
      @click="emit('close')"
    />
  </Transition>
</template>

<style scoped>
/* The text runs on under the buttons of the row. */
.field-lead {
  z-index: 1;
  position: absolute;
  inset-inline-start: 0.125rem;
  inset-block-end: 0.375rem;
}

.field-lead-enter-active,
.field-lead-leave-active {
  transition: opacity var(--numen-motion) ease;
}

.field-lead-enter-from,
.field-lead-leave-to {
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .field-lead-enter-active,
  .field-lead-leave-active {
    transition: none;
  }
}
</style>
