<script setup lang="ts">
/**
 * One file of the vault in a list: the row that opens it. A row `isFresh`, a note just made, is marked for a moment.
 */
import { ListRow } from '@numen/mobile-ui'
import type { FileRowProps } from './FileRow.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<FileRowProps>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string] }>()

/* -------------------------------- Handlers -------------------------------- */
function onOpen(): void {
  emit('open', props.file.path)
}
</script>

<template>
  <div class="file-row" :class="{ 'file-row--fresh': isFresh }">
    <ListRow
      class="file-row__open"
      :title="file.title"
      :meta="meta"
      :detail="detail"
      :when="when"
      :is-search-result="isSearchResult"
      :excerpt="excerpt"
      :kind="file.kind"
      data-testid="file-row"
      :data-path="file.path"
      @open="onOpen"
    />
  </div>
</template>

<style scoped>
.file-row {
  display: flex;
  align-items: stretch;
  border-radius: var(--numen-radius-sheet-row);
  transition: background-color 0.6s ease-out;
}

.file-row--fresh {
  background: var(--numen-selection-match);
  transition: none;
}

/* The icon of a row takes no more than its width, so it starts where the headings of the list do. */
.file-row__open {
  --list-row-height: var(--numen-phone-list-row);
  --list-row-icon: var(--numen-phone-list-icon);

  flex: 1;
  min-inline-size: 0;
}
</style>
