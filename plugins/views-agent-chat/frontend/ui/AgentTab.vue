<script setup lang="ts">
/* --------------------------------- Props ---------------------------------- */
import { computed } from 'vue'
import Agent from './Agent.vue'
import type { AgentModelOption, ComposerChoices, ComposerWords } from '../message-composer'
import type { Turn } from '../types'
import { WORDS as words } from '../words'
import type { AgentTabState } from '../model/useAgentConversation'

const props = defineProps<{ state: AgentTabState }>()

const composerWords: ComposerWords = {
  placeholder: words.ask,
  send: words.send,
  stop: words.stop,
  reasoning: words.reasoning,
  noAgent: words.noAgent,
  noAgentMessage: words.noAgentMessage,
  openSettings: words.openSettings,
  loading: words.loading,
  failed: words.modelsFailed,
}

/* --------------------------------- State ---------------------------------- */
const choices = computed<Partial<ComposerChoices>>(() => {
  const agents = props.state.agents
  if (!agents) return {}
  return {
    options: agents.offered.options.value,
    selectedAgentId: agents.selected.agentId.value,
    selectedModelId: agents.selected.modelId.value,
    reasoningLevels: agents.offered.reasoningLevels.value,
    selectedReasoningId: agents.selected.reasoningId.value,
    pendingAgentIds: agents.offered.pendingAgentIds.value,
    failedAgentIds: agents.offered.failedAgentIds.value,
  }
})

/* -------------------------------- Handlers -------------------------------- */
function onUpdateQuestion(text: string) {
  props.state.draft.setQuestion(text)
}

function onSubmit(text: string) {
  props.state.draft.send(text)
}

function onStop() {
  props.state.conversation.stop()
}

function onOpenTurn(turn: Turn) {
  props.state.draft.openTurnSource(turn)
}

function onFollowLink(turn: Turn, href: string, press: MouseEvent) {
  props.state.addresses.followLink(turn, href, press)
}

function onSelectModel(option: AgentModelOption) {
  props.state.agents?.selectModel(option)
}

function onSelectReasoning(id: string) {
  props.state.agents?.selectReasoningLevel(id)
}

function onOpenChoices() {
  props.state.agents?.listChoices().catch(() => undefined)
}
</script>

<template>
  <Agent
    :model-value="props.state.draft.userQuestion.value"
    :turns="props.state.addresses.turns.value"
    :is-answer-pending="props.state.conversation.isAnswerPending.value"
    :can-submit="props.state.agents?.selected.canSubmit.value ?? true"
    :is-agent-missing="props.state.agents?.offered.isAgentMissing.value ?? false"
    :words="composerWords"
    :choices="choices"
    @update:model-value="onUpdateQuestion"
    @submit="onSubmit"
    @stop="onStop"
    @open="onOpenTurn"
    @follow="onFollowLink"
    @select-model="onSelectModel"
    @select-reasoning="onSelectReasoning"
    @open-choices="onOpenChoices"
    @open-settings="props.state.openSettings()"
  >
    <template #silence>{{ words.noTranscript }}</template>
    <template #failure="{ turn }">
      <button
        v-if="turn.offersSettings"
        type="button"
        class="agent-tab__settings cursor-pointer"
        @click="props.state.openSettings()"
      >
        {{ words.openSettings }}
      </button>
      <template v-else>{{ turn.voice === 'prompt' ? words.unsent : words.stopped }}</template>
    </template>
  </Agent>
</template>

<style scoped>
.agent-tab__settings {
  --underline-offset: 0.2em;
  padding: 0;
  background: none;
  border: 0;
  color: inherit;
  font: inherit;
  text-decoration: underline dotted;
  text-underline-offset: var(--underline-offset);
}
</style>
