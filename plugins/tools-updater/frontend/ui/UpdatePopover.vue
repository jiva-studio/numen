<script setup lang="ts">
/**
 * The details of a new release and the actions on it.
 */
import { computed } from 'vue'
import { Button } from '@numen/ui'
import type { Update } from '../api/updater'
import type { Platform } from '../types'
import { formatReleaseDate, getPlatformMessage } from '../lib/release'
import { WORDS as words } from '../words'
import UpdatePopoverHeader from './UpdatePopoverHeader.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  update: Update
  platform: Platform
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'close'): void
  (event: 'download'): void
  (event: 'release-notes'): void
  (event: 'dismiss'): void
}>()

/* --------------------------------- State ---------------------------------- */
const releaseDate = computed(() => formatReleaseDate(props.update.releasedAt))
const platformMessage = computed(() => getPlatformMessage(props.platform))
const hasNotes = computed(
  () => props.update.notesUrl !== '' && props.update.notesUrl !== props.update.downloadUrl,
)

/* -------------------------------- Handlers -------------------------------- */
function onClose() {
  emit('close')
}

function onDownload() {
  emit('download')
}

function onReleaseNotes() {
  emit('release-notes')
}

function onDismiss() {
  emit('dismiss')
}
</script>

<template>
  <div class="update-popover">
    <UpdatePopoverHeader @close="onClose" />

    <div class="update-popover__body">
      <p class="update-popover__desc">{{ platformMessage }}</p>
      <p class="update-popover__release">
        <span class="update-popover__version">{{ words.version(update.version) }}</span>
        <template v-if="releaseDate">{{ ` · ${words.releasedOn} ${releaseDate}` }}</template>
      </p>
    </div>

    <footer class="update-popover__actions">
      <Button size="small" @click="onDownload">{{ words.download }}</Button>
      <Button v-if="hasNotes" variant="outline" size="small" @click="onReleaseNotes">
        {{ words.releaseNotes }}
      </Button>
      <Button variant="ghost" size="small" class="update-popover__dismiss-btn" @click="onDismiss">
        {{ words.dismiss }}
      </Button>
    </footer>
  </div>
</template>
