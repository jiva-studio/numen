<script setup lang="ts">
/**
 * Placeholder displayed in place of a saved tab that could not be restored. The other saved tabs
 * open as usual.
 */
import { ErrorState } from '@numen/ui'
import { t } from '@/shared/lib/t'
import type { RestoreFailedState } from '../model/restoreFailed'

defineProps<{
  state: RestoreFailedState
}>()
</script>

<template>
  <ErrorState :heading="t('tabs.notRestored')" :message="state.message" />
</template>
