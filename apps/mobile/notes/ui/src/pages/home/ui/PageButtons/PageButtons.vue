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
  <FloatingButton
    v-if="isNote"
    :label="isEditing ? t('common.done') : t('home.edit')"
    data-testid="edit"
    @click="onEdit"
  >
    <Check v-if="isEditing" :size="20" aria-hidden="true" />
    <Pencil v-else :size="20" aria-hidden="true" />
  </FloatingButton>
</template>
