<script setup lang="ts">
import { t } from '@/shared/lib/t'
import type { FileTextState } from '../model/useFileText'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  title: string
  state: FileTextState
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ transcribe: [] }>()
</script>

<template>
  <article class="file-text-page" data-testid="file-text-page">
    <h1 class="file-text-page__title">{{ title }}</h1>
    <p v-if="state.kind === 'text'" class="file-text-page__prose">
      {{ state.text || t('fileText.noSpeech') }}
    </p>
    <p v-else-if="state.kind === 'loading'" role="status">{{ t('fileText.loading') }}</p>
    <p v-else-if="state.kind === 'pending'" role="status">{{ t('fileText.pending') }}</p>
    <template v-else>
      <p v-if="state.kind === 'error'" role="alert">{{ state.message }}</p>
      <p v-if="state.kind === 'stopped'" role="alert">{{ t('fileText.stopped') }}</p>
      <p
        v-if="(state.kind === 'stopped' || state.kind === 'error') && state.text"
        class="file-text-page__prose"
      >
        {{ state.text }}
      </p>
      <button
        v-if="state.kind !== 'error' || !state.isFollowing"
        class="file-text-page__action"
        type="button"
        @click="emit('transcribe')"
      >
        {{ state.kind === 'stopped' ? t('fileText.retry') : t('fileText.transcribe') }}
      </button>
    </template>
  </article>
</template>

<style scoped>
.file-text-page {
  box-sizing: border-box;
  block-size: 100%;
  overflow-y: auto;
  padding: 4rem 1.5rem calc(var(--numen-float-above) + 2rem);
  color: var(--numen-ink);
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height-loose);
}

.file-text-page__title {
  margin: 0 0 1rem;
  overflow-wrap: anywhere;
  font-size: var(--numen-phone-title);
  line-height: var(--numen-line-height-snug);
}

.file-text-page__prose {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.file-text-page__action {
  padding: 0.5rem 1rem;
  border: var(--numen-stroke) solid var(--numen-field-border);
  border-radius: var(--numen-radius-field);
  background: var(--numen-field-bg);
  color: inherit;
  font: inherit;
}
</style>
