<script setup lang="ts">
/**
 * The details of a new release and the actions on it.
 */
import { computed } from 'vue'
import { Button } from '@numen/ui'
import type { Update } from '../api/updater'
import type { Platform } from '../types'
import { formatReleaseDate, getPlatformMessage } from '../lib/release'
import { t } from '../lib/t'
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
        <span class="update-popover__version">
          {{ t('update.version', { version: update.version }) }}
        </span>
        <template v-if="releaseDate">
          {{ ` · ${t('update.releasedOn', { date: releaseDate })}` }}
        </template>
      </p>
    </div>

    <footer class="update-popover__actions">
      <Button size="small" @click="onDownload">{{ t('update.download') }}</Button>
      <Button v-if="hasNotes" variant="outline" size="small" @click="onReleaseNotes">
        {{ t('update.releaseNotes') }}
      </Button>
      <Button variant="ghost" size="small" class="update-popover__dismiss-btn" @click="onDismiss">
        {{ t('update.dismiss') }}
      </Button>
    </footer>
  </div>
</template>
