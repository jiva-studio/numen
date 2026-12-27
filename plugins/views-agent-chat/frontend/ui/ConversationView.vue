<script setup lang="ts">
/**
 * The view of the `conversation` capability, drawn into a panel of the plugin that mounts it.
 */
import { computed, useTemplateRef } from 'vue'
import type { conversationview } from '@numen/plugin-sdk/contracts'
import Agent from './Agent.vue'
import type { ComposerChoices, ComposerWords } from '../message-composer'
import { WORDS as words } from '../words'
import { useConversationView } from '../model/useConversationView'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ context: conversationview.Context }>()

// The panel it is mounted in may still be moving, so taking the keyboard scrolls nothing.
defineExpose({ focus: () => agent.value?.focus({ preventScroll: true }) })

/* --------------------------------- State ---------------------------------- */
const view = useConversationView(props.context)
const agent = useTemplateRef<InstanceType<typeof Agent>>('agent')

const composerWords: Partial<ComposerWords> = {
  placeholder: view.placeholder,
  send: words.send,
  stop: words.stop,
  reasoning: words.reasoning,
  loading: words.loading,
  failed: words.modelsFailed,
}

const choices = computed<ComposerChoices>(() => ({
  options: view.agents.offered.options.value,
  selectedAgentId: view.agents.selected.agentId.value,
  selectedModelId: view.agents.selected.modelId.value,
  reasoningLevels: view.agents.offered.reasoningLevels.value,
  selectedReasoningId: view.agents.selected.reasoningId.value,
  pendingAgentIds: view.agents.offered.pendingAgentIds.value,
  failedAgentIds: view.agents.offered.failedAgentIds.value,
}))

const onOpenChoices = () => {
  view.agents.listChoices().catch(() => undefined)
}
</script>

<template>
  <Agent
    ref="agent"
    class="conversation"
    :model-value="view.question.value"
    :turns="view.turns.value"
    :is-answer-pending="view.isAnswerPending.value"
    :can-submit="view.agents.selected.canSubmit.value"
    :words="composerWords"
    :choices="choices"
    @update:model-value="view.setQuestion"
    @submit="view.send"
    @stop="view.stop"
    @select-model="view.agents.selectModel"
    @select-reasoning="view.agents.selectReasoningLevel"
    @open-choices="onOpenChoices"
  >
    <template #silence>{{ words.noTranscript }}</template>
    <template #failure="{ turn }">
      {{ turn.voice === 'prompt' ? words.unsent : words.stopped }}
    </template>
  </Agent>
</template>

<style scoped>
.conversation {
  flex: 1;
  min-block-size: 0;
}
</style>
