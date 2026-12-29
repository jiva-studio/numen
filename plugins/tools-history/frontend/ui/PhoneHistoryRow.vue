<script setup lang="ts">
/** One file of the history of the phone, with what was done and when at its end; a deleted file does not open. */
import { computed } from 'vue'
import { FileInput, FilePen, FilePlus, Trash2 } from '@lucide/vue'
import { getDateLocale } from '@numen/ui'
import { getFileKind, getFilePath, type FileChange } from '../lib/days'
import { formatClock, getFileMeta, getTitle } from '../lib/dayText'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ file: FileChange; isInRun?: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string] }>()

/* --------------------------------- State ---------------------------------- */
const ICONS = { write: FilePen, create: FilePlus, move: FileInput, remove: Trash2 }
const kind = computed(() => getFileKind(props.file))
const isDeleted = computed(() => kind.value === 'remove')
const time = computed(() => formatClock(props.file.change.time, getDateLocale()))

/* -------------------------------- Handlers -------------------------------- */
function onOpen(): void {
  if (!isDeleted.value) emit('open', getFilePath(props.file))
}
</script>

<template>
  <component
    :is="isDeleted ? 'div' : 'button'"
    :type="isDeleted ? undefined : 'button'"
    class="history-phone-row"
    :class="{ 'history-phone-row--deleted': isDeleted }"
    data-testid="history-row"
    @click="onOpen"
  >
    <span class="history-phone-row__icon">
      <component :is="ICONS[kind]" :size="18" aria-hidden="true" />
    </span>
    <span class="history-phone-row__text history-phone-row__title">{{ getTitle(file) }}</span>
    <span class="history-phone-row__end">
      <span class="history-phone-row__meta">{{ getFileMeta(file) }}</span>
      <span v-if="!isInRun" class="history-phone-row__time">{{ ` · ${time}` }}</span>
    </span>
  </component>
</template>

<style scoped src="./phoneRow.css"></style>
