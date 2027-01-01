<script setup lang="ts">
/**
 * What the workspace shows in place of its tabs when the window could not load what it opens with.
 */
import { ErrorState } from '@numen/ui'
import { t } from '@/shared/lib/t'

/* ----------------------------- Props & Emits ------------------------------ */
defineProps<{
  message: string
}>()

const emit = defineEmits<{
  retry: []
}>()
</script>

<template>
  <ErrorState
    :message="t('start.loadFailed', { message })"
    :retry-label="t('start.retry')"
    @retry="emit('retry')"
  />
</template>
