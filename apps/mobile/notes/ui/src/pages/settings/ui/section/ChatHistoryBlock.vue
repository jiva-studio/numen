<script setup lang="ts">
/** The saved chats: how long the phone keeps them, chosen in a sheet, and the deletion of those of the open vault. */
import { computed, onMounted, ref } from 'vue'
import { ActionSheet, PageNote, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { ChatSettingsApi } from '@/features/agent-chat'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { CHAT_PERIODS } from '../../lib/chatPeriods'
import { useChatDeletion } from '../../model/useChatDeletion'
import { useChatRetention } from '../../model/useChatRetention'
import { WORDS } from '../../words'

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
const periodText = computed(
  () => CHAT_PERIODS.find((one) => one.id === choice.value)?.text ?? choice.value,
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
      :title="WORDS.keepChats"
      :detail="WORDS.allVaults"
      :value="periodText"
      :is-static="!choice"
      @open="isChoosing = true"
    />
    <ValueRow :title="WORDS.deleteData" :detail="WORDS.currentVault" @open="onAskDelete" />
  </SettingsGroup>
  <PageNote v-if="problem" tone="alarm" role="alert">{{ problem }}</PageNote>

  <ActionSheet
    v-model:open="isChoosing"
    :title="WORDS.keepChats"
    :detail="WORDS.allVaults"
    :items="CHAT_PERIODS"
    :current="choice"
    :cancel-label="WORDS.cancel"
    @act="onChoose"
  />
  <ActionSheet
    v-if="preview"
    open
    :title="WORDS.keepChats"
    :detail="WORDS.affectedChats(preview.affectedCount)"
    :items="[]"
    :done-label="WORDS.apply"
    done-tone="alarm"
    :cancel-label="WORDS.cancel"
    @cancel="onKeepPeriod"
    @done="onApply"
  />
  <ActionSheet
    v-if="asked"
    open
    :title="WORDS.deleteData"
    :detail="WORDS.deleteChats(asked.vault.name, asked.count)"
    :items="[]"
    :done-label="WORDS.delete"
    done-tone="alarm"
    :cancel-label="WORDS.cancel"
    @cancel="onKeepChats"
    @done="onDelete"
  />
</template>
