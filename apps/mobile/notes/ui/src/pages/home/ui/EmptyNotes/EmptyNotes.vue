<script setup lang="ts">
/**
 * What the notes show in place of rows while the phone has no files of the vault: that the notes are downloading, that
 * the vault is not downloaded with the `reason`, or, once the first download ended, that there are none, with a button
 * emitted as `new-note`. While the state of the download is unknown it shows nothing.
 */
import { Inbox } from '@lucide/vue'
import { EmptyState, NoticeCard } from '@numen/mobile-ui'
import { LoadingIndicator } from '@numen/ui'
import type { FirstDownload } from '@/entities/synced-vault'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ state: FirstDownload['state']; reason: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'new-note': [] }>()

/* -------------------------------- Handlers -------------------------------- */
function onNewNote(): void {
  emit('new-note')
}
</script>

<template>
  <EmptyState
    v-if="state === 'ended'"
    :title="t('home.emptyTitle')"
    :hint="t('home.emptyHint')"
    :action-label="t('home.emptyCreate')"
    data-testid="notes-empty"
    @act="onNewNote"
  >
    <template #icon><Inbox /></template>
  </EmptyState>
  <div v-else class="empty-notes" :aria-busy="state === 'running'">
    <LoadingIndicator
      v-if="state === 'running'"
      :label="t('home.notesDownloading')"
      :delay="0"
      data-testid="notes-downloading"
    />
    <NoticeCard
      v-else-if="state === 'failed'"
      class="empty-notes__notice"
      :title="t('home.vaultNotDownloaded')"
      :text="reason"
      data-testid="notes-not-downloaded"
    />
  </div>
</template>

<style scoped>
.empty-notes {
  display: grid;
  place-items: center;
  padding: 1.25rem;
}

.empty-notes__notice {
  margin: 0;
}
</style>
