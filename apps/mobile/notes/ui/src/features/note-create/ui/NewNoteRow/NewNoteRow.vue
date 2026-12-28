<script setup lang="ts">
/** The row of a search that makes a note called `title`, emitted as `create`. */
import { ListRow } from '@numen/mobile-ui'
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
  <ListRow
    :title="t('noteCreate.createNote', { title })"
    :has-leading-icon="false"
    data-testid="create-note"
    @open="onCreate"
  />
</template>
