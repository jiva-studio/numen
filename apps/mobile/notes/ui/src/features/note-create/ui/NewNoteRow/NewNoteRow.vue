<script setup lang="ts">
/** The row of a search that makes a note called `title`, emitted as `create`. */
import { FilePlus } from '@lucide/vue'
import { ListRow } from '@numen/mobile-ui'
import { WORDS } from '../../words'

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
    :title="`${WORDS.createNote} “${title}”`"
    :icon="FilePlus"
    data-testid="create-note"
    @open="onCreate"
  />
</template>
