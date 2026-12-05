<script setup lang="ts">
/** The head band of a dialog: the title, the hint under it and the button that closes the dialog. */
import { X } from '@lucide/vue'

defineProps<{ label: string; hint: string; titleId: string; hintId: string }>()

const emit = defineEmits<{ (event: 'close'): void }>()
</script>

<template>
  <header class="dialog__head">
    <h2 :id="titleId" class="dialog__title">{{ label }}</h2>
    <p v-if="hint !== ''" :id="hintId" class="dialog__hint">{{ hint }}</p>
    <button type="button" class="dialog__close" aria-label="Close" @click="emit('close')">
      <X :size="16" aria-hidden="true" />
    </button>
  </header>
</template>
