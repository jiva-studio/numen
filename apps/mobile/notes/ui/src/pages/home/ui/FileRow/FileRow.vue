<script setup lang="ts">
/**
 * One file of the vault in a list: the row that opens it and, for a file other than a note that is on the phone,
 * the button that removes its download. The vault keeps the file. A row `isFresh`, a note just made, is marked for a
 * moment.
 */
import { computed } from 'vue'
import { CloudOff } from '@lucide/vue'
import { ListRow } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import type { FileRowProps } from './FileRow.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<FileRowProps>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string]; drop: [path: string] }>()

/* --------------------------------- State ---------------------------------- */
const canDrop = computed(() => !props.file.isNote && !props.file.isAbsent)

/* -------------------------------- Handlers -------------------------------- */
function onOpen(): void {
  emit('open', props.file.path)
}

function onDrop(): void {
  emit('drop', props.file.path)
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
      :is-absent="file.isAbsent"
      :absent-label="t('home.absent')"
      data-testid="file-row"
      :data-path="file.path"
      @open="onOpen"
    />
    <button
      v-if="canDrop"
      type="button"
      class="file-row__drop"
      :aria-label="t('home.removeDownload', { title: file.title })"
      data-testid="drop-download"
      :data-path="file.path"
      @click="onDrop"
    >
      <CloudOff :size="20" aria-hidden="true" />
    </button>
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

.file-row__drop {
  display: grid;
  flex: none;
  place-items: center;
  inline-size: 3rem;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--numen-hushed);
  cursor: pointer;
}

.file-row__drop:active {
  background: var(--numen-selection-match);
}

.file-row__drop:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}
</style>
