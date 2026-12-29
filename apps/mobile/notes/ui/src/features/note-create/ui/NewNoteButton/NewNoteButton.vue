<script setup lang="ts">
/** The button under the results of a search that makes a note called `title`, emitted as `create`. */
import { Plus } from '@lucide/vue'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ title: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ create: [] }>()

/* -------------------------------- Handlers -------------------------------- */
function onCreate(): void {
  emit('create')
}
</script>

<template>
  <button
    type="button"
    class="new-note-button sheet-button-numen"
    data-testid="create-note"
    @click="onCreate"
  >
    <Plus class="new-note-button__icon" :size="18" aria-hidden="true" />
    <span class="new-note-button__text">{{ t('noteCreate.createNote', { title }) }}</span>
  </button>
</template>

<style scoped>
.new-note-button {
  flex: none;
  inline-size: 100%;
}

.new-note-button__icon {
  flex: none;
}

.new-note-button__text {
  min-inline-size: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
