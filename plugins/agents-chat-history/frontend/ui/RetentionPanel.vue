<script setup lang="ts">
/** The Keep chats row of the plugin's settings: a select of periods, and the question before chats are deleted. */
import { onMounted } from 'vue'
import { Button, ConfirmDialog, Select, reportFailure, runInBackground } from '@numen/ui'
import type { RetentionClient } from '../api/retention'
import { listPeriodChoices } from '../lib/periods'
import { t } from '../lib/t'
import { useRetention } from '../model/useRetention'

defineOptions({ inheritAttrs: false })

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ client?: RetentionClient }>()

/* --------------------------------- State ---------------------------------- */
const retention = useRetention(props.client)
const { choice, preview, problem, cancel: onCancel } = retention

/* --------------------------------- Hooks ---------------------------------- */
onMounted(onLoad)

/* -------------------------------- Handlers -------------------------------- */
function onLoad(): void {
  runInBackground(retention.load(), reportFailure)
}

function onChoose(id: string): void {
  runInBackground(retention.choose(id), reportFailure)
}

function onApply(): void {
  runInBackground(retention.apply(), reportFailure)
}
</script>

<template>
  <section class="settings-card" :aria-label="t('retention.keepChats')">
    <div class="retention__row">
      <div class="retention__label">
        <span class="retention__name">{{ t('retention.keepChats') }}</span>
        <span class="retention__detail">{{ t('retention.thisVault') }}</span>
      </div>
      <Select
        :model-value="choice"
        :choices="listPeriodChoices()"
        :name="t('retention.keepChats')"
        :search-name="t('retention.keepChats')"
        :aria-label="t('retention.keepChats')"
        empty-text=""
        :is-disabled="!choice"
        @update:model-value="onChoose"
      />
    </div>
    <div v-if="problem" class="retention__problem">
      <p class="text-small text-alarm" role="alert">{{ problem }}</p>
      <Button v-if="!choice" variant="outline" @click="onLoad">{{ t('retention.retry') }}</Button>
    </div>
    <ConfirmDialog
      v-if="preview"
      :label="t('retention.keepChats')"
      :text="t('retention.affectedChats', { count: preview.affectedCount })"
      tone="danger"
      :close-label="t('retention.close')"
      :cancel-text="t('retention.cancel')"
      :confirm-text="t('retention.apply')"
      @cancel="onCancel"
      @confirm="onApply"
    />
  </section>
</template>

<style scoped>
.retention__row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) var(--settings-control);
  align-items: center;
  gap: 0.5rem var(--numen-panel-gap);
  box-sizing: border-box;
  min-block-size: var(--settings-row-min);
  padding-block: var(--settings-row-pad);
}

.retention__label {
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
  min-inline-size: 0;
}

.retention__name {
  color: var(--numen-ink);
  font-weight: var(--numen-weight-medium);
}

.retention__detail {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.retention__problem {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0.5rem;
  padding-block-end: var(--settings-row-pad);
}

@container (max-width: 34rem) {
  .retention__row {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
