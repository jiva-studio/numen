<script setup lang="ts">
import { Button } from '@numen/ui'
import type { InstallationPlugin } from '../types'
import { useHistoryDataDeletion } from '../model/useHistoryDataDeletion'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ files: InstallationPlugin['files'] }>()

/* --------------------------------- State ---------------------------------- */
const { isAsking, problem, ask, cancel, confirm } = useHistoryDataDeletion(props.files)
</script>

<template>
  <div class="history-data">
    <div class="settings-card history-data__row">
      <span>{{ t('settings.historyData.name') }}</span>
      <Button variant="danger" @click="ask">
        {{ t('settings.historyData.delete') }}
      </Button>
    </div>
    <div
      v-if="isAsking"
      class="history-data__asking"
      role="alert"
      :aria-label="t('settings.historyData.delete')"
    >
      <span>{{ t('settings.historyData.question') }}</span>
      <span class="history-data__answers">
        <Button variant="danger" @click="confirm">
          {{ t('settings.historyData.confirm') }}
        </Button>
        <Button variant="outline" @click="cancel">
          {{ t('settings.historyData.keep') }}
        </Button>
      </span>
    </div>
    <p v-if="problem" class="history-data__problem" role="alert">{{ problem }}</p>
  </div>
</template>

<style scoped>
.history-data {
  --asking-gap: 0.375rem;
  --asking-pad-block: 0.5rem;
  --asking-pad-inline: 0.75rem;
}

.history-data__row,
.history-data__asking {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--asking-gap);
}

.history-data__row {
  min-block-size: var(--settings-row-min);
  color: var(--numen-ink);
  font-weight: var(--numen-weight-medium);
}

.history-data__asking {
  margin-block-start: var(--asking-gap);
  padding: var(--asking-pad-block) var(--asking-pad-inline);
  border: var(--numen-stroke) solid var(--numen-alarm);
  border-radius: var(--numen-radius-tight);
  color: var(--numen-ink);
}

.history-data__answers {
  display: flex;
  gap: var(--asking-gap);
}

.history-data__problem {
  margin: var(--asking-gap) 0 0;
  color: var(--numen-alarm);
  font-size: var(--numen-text-1);
}
</style>
