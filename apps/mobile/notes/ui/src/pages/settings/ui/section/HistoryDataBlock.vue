<script setup lang="ts">
/** The deletion of the history of the open vault. */
import { ActionSheet, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { HistoryDataApi } from '@/features/history-data'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { useHistoryDeletion } from '../../model/useHistoryDeletion'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ api: HistoryDataApi }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ failure: [failure: ActionFailure] }>()

/* --------------------------------- State ---------------------------------- */
const deletion = useHistoryDeletion(props.api, (failure) => emit('failure', failure))
const { asked, cancel: onKeep } = deletion

/* -------------------------------- Handlers -------------------------------- */
function onAskDelete(): void {
  runInBackground(deletion.ask(), reportFailure)
}

function onDelete(): void {
  runInBackground(deletion.remove(), reportFailure)
}
</script>

<template>
  <SettingsGroup>
    <ValueRow
      :title="t('settings.history.deleteData')"
      :detail="t('settings.history.currentVault')"
      data-testid="delete-history"
      @open="onAskDelete"
    />
  </SettingsGroup>
  <ActionSheet
    v-if="asked"
    open
    :title="t('settings.history.deleteData')"
    :detail="t('settings.history.deleteQuestion', { name: asked.name })"
    :items="[]"
    :done-label="t('common.delete')"
    done-tone="alarm"
    :cancel-label="t('common.cancel')"
    @cancel="onKeep"
    @done="onDelete"
  />
</template>
