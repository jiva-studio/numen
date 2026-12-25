<script setup lang="ts">
/** The Keep chats row of the plugin's settings: a select of periods, and the question before chats are deleted. */
import { onMounted } from 'vue'
import { Button, ConfirmDialog, Select, reportFailure, runInBackground } from '@numen/ui'
import { createRetentionApi, type RetentionClient } from '../api/retention'
import { PERIOD_CHOICES } from '../lib/periods'
import { useRetention } from '../model/useRetention'
import { WORDS } from '../words'

defineOptions({ inheritAttrs: false })

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ client?: RetentionClient }>()

/* --------------------------------- State ---------------------------------- */
const retention = useRetention(props.client ?? createRetentionApi())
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
  <section class="settings-card" :aria-label="WORDS.keepChats">
    <div class="retention__row">
      <div class="retention__label">
        <span class="retention__name">{{ WORDS.keepChats }}</span>
        <span class="retention__detail">{{ WORDS.allVaults }}</span>
      </div>
      <Select
        :model-value="choice"
        :choices="PERIOD_CHOICES"
        :name="WORDS.keepChats"
        :search-name="WORDS.keepChats"
        :aria-label="WORDS.keepChats"
        empty-text=""
        :is-disabled="!choice"
        @update:model-value="onChoose"
      />
    </div>
    <div v-if="problem" class="retention__problem">
      <p class="text-small text-alarm" role="alert">{{ problem }}</p>
      <Button v-if="!choice" variant="outline" @click="onLoad">{{ WORDS.retry }}</Button>
    </div>
    <ConfirmDialog
      v-if="preview"
      :label="WORDS.keepChats"
      :text="WORDS.affectedChats(preview.affectedCount)"
      tone="danger"
      :close-label="WORDS.close"
      :cancel-text="WORDS.cancel"
      :confirm-text="WORDS.apply"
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
