<script setup lang="ts">
/** The buttons of a page open over the views, in the floating bar: Back, and for a note Edit or Done. */
import { Check, ChevronLeft, Pencil } from '@lucide/vue'
import { FloatingButton } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ isNote: boolean; isEditing: boolean }>()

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
  <FloatingButton :label="t('common.back')" data-testid="back" @click="onBack">
    <ChevronLeft :size="22" aria-hidden="true" />
  </FloatingButton>
  <Transition name="page-buttons-edit" @before-leave="$event.toggleAttribute('inert', true)">
    <FloatingButton
      v-if="isNote"
      class="page-buttons__edit"
      :label="isEditing ? t('common.done') : t('home.edit')"
      data-testid="edit"
      @click="onEdit"
    >
      <Transition name="page-buttons-icon">
        <Check v-if="isEditing" class="page-buttons__icon" :size="20" aria-hidden="true" />
        <Pencil v-else class="page-buttons__icon" :size="20" aria-hidden="true" />
      </Transition>
    </FloatingButton>
  </Transition>
</template>

<style scoped>
/* One icon fades into the other in the same place. */
.page-buttons__icon {
  grid-area: 1 / 1;
}

.page-buttons-edit-enter-active,
.page-buttons-edit-leave-active,
.page-buttons-icon-enter-active,
.page-buttons-icon-leave-active {
  transition:
    opacity var(--numen-motion) ease,
    transform var(--numen-motion) var(--numen-easing);
}

.page-buttons-edit-enter-from,
.page-buttons-edit-leave-to,
.page-buttons-icon-enter-from,
.page-buttons-icon-leave-to {
  opacity: 0;
  transform: scale(0.6);
}

@media (prefers-reduced-motion: reduce) {
  .page-buttons__edit,
  .page-buttons__icon {
    transition: none;
  }
}
</style>
