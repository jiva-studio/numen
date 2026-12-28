<script setup lang="ts">
/**
 * The tab of a file whose bytes are being brought onto this device: one ring, filled to the share
 * brought where it is known, with the file name and the size; the failure and a retry once it fails.
 */
import { computed } from 'vue'
import { TriangleAlert } from '@lucide/vue'
import { Button, ProgressRing } from '@numen/ui'
import type { DownloadState } from '../model/createDownloadTabs'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  state: DownloadState
}>()

/* --------------------------------- State ---------------------------------- */
const view = computed(() => props.state.view.value)
const isFailed = computed(() => view.value.failure !== '')
const caption = computed(() => [view.value.title, view.value.size].filter(Boolean).join(' · '))
</script>

<template>
  <div class="download-pane" role="status" :aria-busy="!isFailed">
    <div class="download-pane__content">
      <TriangleAlert v-if="isFailed" class="download-pane__icon" aria-hidden="true" />
      <ProgressRing
        v-else
        class="download-pane__ring"
        size="large"
        :value="view.progress"
        :label="t('tabs.downloading')"
      />
      <h3 class="download-pane__title">{{ isFailed ? view.failure : t('tabs.downloading') }}</h3>
      <p class="download-pane__text">{{ caption }}</p>
      <Button v-if="isFailed" variant="ghost" size="small" @click="state.retry()">
        {{ t('common.tryAgain') }}
      </Button>
    </div>
  </div>
</template>

<style scoped>
.download-pane {
  --pad: 2rem;
  display: flex;
  align-items: center;
  justify-content: center;
  inline-size: 100%;
  block-size: 100%;
  padding: var(--pad);
  box-sizing: border-box;
}

.download-pane__content {
  --max-width: 28rem;
  --gap: 0.5rem;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--gap);
  text-align: center;
  max-inline-size: var(--max-width);
}

.download-pane__ring {
  color: var(--numen-accent);
}

.download-pane__icon {
  --size: 2.5rem;
  inline-size: var(--size);
  block-size: var(--size);
  color: var(--numen-caution-fg);
}

.download-pane__title {
  margin: 0;
  font-size: var(--numen-text-4);
  font-weight: var(--numen-weight-semibold);
  color: var(--numen-ink);
  overflow-wrap: anywhere;
}

.download-pane__text {
  margin: 0;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  line-height: var(--numen-line-height);
  overflow-wrap: anywhere;
}
</style>
