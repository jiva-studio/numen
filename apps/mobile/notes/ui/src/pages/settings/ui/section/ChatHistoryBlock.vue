<script setup lang="ts">
/** The saved chats: how long the phone keeps them, chosen in a sheet, and the deletion of those of the open vault. */
import { computed, onMounted, ref } from 'vue'
import { ActionSheet, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { ChatSettingsApi } from '@/features/agent-chat'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { useProblemNotices } from '@/shared/model/useProblemNotices'
import { getChatPeriods } from '../../lib/chatPeriods'
import { useChatDeletion } from '../../model/useChatDeletion'
import { useChatRetention } from '../../model/useChatRetention'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ api: ChatSettingsApi }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ failure: [failure: ActionFailure] }>()

/* --------------------------------- State ---------------------------------- */
const retention = useChatRetention(props.api.retention, (failure) => emit('failure', failure))
const deletion = useChatDeletion(props.api, (failure) => emit('failure', failure))
const { choice, preview, problem, cancel: onKeepPeriod } = retention
const { asked, cancel: onKeepChats } = deletion
const isChoosing = ref(false)
const periods = computed(getChatPeriods)
const periodText = computed(
  () => periods.value.find((one) => one.id === choice.value)?.text ?? choice.value,
)

useProblemNotices(
  () => [problem.value],
  (failure) => emit('failure', failure),
)

/* --------------------------------- Hooks ---------------------------------- */
onMounted(() => runInBackground(retention.load(), reportFailure))

/* -------------------------------- Handlers -------------------------------- */
function onChoose(id: string): void {
  runInBackground(retention.choose(id), reportFailure)
}

function onApply(): void {
  runInBackground(retention.apply(), reportFailure)
}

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
      :title="t('settings.chats.keepChats')"
      :value="periodText"
      :is-static="!choice"
      @open="isChoosing = true"
    />
    <ValueRow
      :title="t('settings.chats.deleteData')"
      :detail="t('settings.chats.currentVault')"
      @open="onAskDelete"
    />
  </SettingsGroup>

  <ActionSheet
    v-model:open="isChoosing"
    :title="t('settings.chats.keepChats')"
    :detail="t('settings.chats.allVaults')"
    :items="periods"
    :current="choice"
    :cancel-label="t('common.cancel')"
    @act="onChoose"
  />
  <ActionSheet
    v-if="preview"
    open
    :title="t('settings.chats.keepChats')"
    :detail="t('settings.chats.affected', { count: preview.affectedCount })"
    :items="[]"
    :done-label="t('settings.chats.apply')"
    done-tone="alarm"
    :cancel-label="t('common.cancel')"
    @cancel="onKeepPeriod"
    @done="onApply"
  />
  <ActionSheet
    v-if="asked"
    open
    :title="t('settings.chats.deleteData')"
    :detail="t('settings.chats.deleteQuestion', { name: asked.vault.name, count: asked.count })"
    :items="[]"
    :done-label="t('common.delete')"
    done-tone="alarm"
    :cancel-label="t('common.cancel')"
    @cancel="onKeepChats"
    @done="onDelete"
  />
</template>
