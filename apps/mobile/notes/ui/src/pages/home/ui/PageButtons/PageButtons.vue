<script setup lang="ts">
/** The buttons of a page open over the views, in the floating bar: Back, and for a note Edit or Done. */
import { Check, ChevronLeft, Pencil } from '@lucide/vue'
import { FloatingButton } from '@numen/mobile-ui'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ isNote: boolean; isEditing: boolean; isEmbedded?: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ back: []; edit: [] }>()

/* -------------------------------- Handlers -------------------------------- */
function onBack(): void {
  emit('back')
}

function onEdit(): void {
  emit('edit')
}
</script>

<template>
  <FloatingButton
    :class="{ 'page-buttons__back--embedded': isEmbedded }"
    :label="WORDS.back"
    data-testid="back"
    @click="onBack"
  >
    <ChevronLeft :size="22" aria-hidden="true" />
  </FloatingButton>
  <FloatingButton
    v-if="isNote"
    :label="isEditing ? WORDS.done : WORDS.edit"
    data-testid="edit"
    @click="onEdit"
  >
    <Check v-if="isEditing" :size="20" aria-hidden="true" />
    <Pencil v-else :size="20" aria-hidden="true" />
  </FloatingButton>
</template>

<style scoped>
.page-buttons__back--embedded {
  min-inline-size: 2.5rem;
  block-size: 2.5rem;
  border: 0;
  background: transparent;
  box-shadow: none;
  color: var(--numen-hushed);
  backdrop-filter: none;
}
</style>
