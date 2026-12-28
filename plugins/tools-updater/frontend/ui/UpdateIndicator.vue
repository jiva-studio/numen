<script setup lang="ts">
/**
 * The title bar indicator of a new release, and the popover with its details.
 */
import { computed } from 'vue'
import { Popover } from '@numen/ui'
import type { Update } from '../api/updater'
import { getTooltip } from '../model/tooltip'
import type { Platform } from '../types'
import { t } from '../lib/t'
import UpdatePopover from './UpdatePopover.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  version: string
  update: Update | null
  platform: Platform
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'download'): void
  (event: 'release-notes'): void
  (event: 'dismiss'): void
}>()

/* --------------------------------- State ---------------------------------- */
const tooltip = computed(() => (props.update ? getTooltip(props.version, props.update) : ''))

/* -------------------------------- Handlers -------------------------------- */
function onDownload(close: () => void): void {
  emit('download')
  close()
}

function onReleaseNotes(close: () => void): void {
  emit('release-notes')
  close()
}

function onDismiss(close: () => void): void {
  emit('dismiss')
  close()
}
</script>

<template>
  <Popover
    v-if="update"
    class="update-indicator"
    trigger-class="update-indicator__trigger"
    tone="accent"
    :title="t('update.title')"
    :label="tooltip"
  >
    <template #trigger>
      <span class="update-indicator__label">
        {{ t('update.version', { version: update.version }) }}
      </span>
    </template>
    <template #default="{ close }">
      <UpdatePopover
        :update="update"
        :platform="platform"
        @close="close"
        @download="onDownload(close)"
        @release-notes="onReleaseNotes(close)"
        @dismiss="onDismiss(close)"
      />
    </template>
  </Popover>
</template>
