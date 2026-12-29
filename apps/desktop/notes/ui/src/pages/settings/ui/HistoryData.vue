<script setup lang="ts">
/**
 * The deletion of the history of the shown vault, which the person confirms before it is asked for.
 */
import { ref } from 'vue'
import { Button, reportFailure, runInBackground } from '@numen/ui'
import type { InstallationPlugin } from '../types'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ files: InstallationPlugin['files'] }>()

/* --------------------------------- State ---------------------------------- */
const isAsking = ref(false)
const problem = ref('')

/** The id the history is declared under among the data of a vault. */
const HISTORY_DATA_ID = 'history'

/* -------------------------------- Handlers -------------------------------- */
function onDelete(): void {
  isAsking.value = true
}

function onKeep(): void {
  isAsking.value = false
}

function onConfirm(): void {
  isAsking.value = false
  runInBackground(remove(), reportFailure)
}

/* -------------------------------- Helpers --------------------------------- */
async function remove(): Promise<void> {
  problem.value = await props.files.deletePluginData(HISTORY_DATA_ID)
}
</script>

<template>
  <div class="history-data">
    <div class="settings-card history-data__row">
      <span>{{ t('settings.historyData.name') }}</span>
      <Button variant="danger" @click="onDelete">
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
        <Button variant="danger" @click="onConfirm">
          {{ t('settings.historyData.confirm') }}
        </Button>
        <Button variant="outline" @click="onKeep">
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
  font-weight: 500;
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
