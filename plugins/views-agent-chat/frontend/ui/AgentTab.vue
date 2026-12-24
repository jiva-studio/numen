<script setup lang="ts">
/* --------------------------------- Props ---------------------------------- */
import { computed, ref } from 'vue'
import { Button } from '@numen/ui'
import { Plus, Search } from '@lucide/vue'
import AgentHistory from './AgentHistory.vue'
import AgentHistoryMenu from './AgentHistoryMenu.vue'
import { useHistoryActions } from '../model/useHistoryActions'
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
const isSearching = ref(false)
const history = computed(() => props.state.history)
const actions = useHistoryActions(props.state.history)
const isWelcome = computed(() => !!history.value && !props.state.addresses.turns.value.length)
const agentTitle = computed(() => {
  const { options, selectedAgentId } = choices.value
  return options?.find((option) => option.agentId === selectedAgentId)?.agentTitle ?? words.numen
})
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
  isSearching.value = false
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
  <div class="agent-tab" @contextmenu="actions.onMenu($event)">
    <div
      v-if="history && !isSearching"
      class="agent-tab__toolbar"
      :class="{ 'agent-tab__toolbar--floating': isWelcome }"
    >
      <Button
        v-if="isWelcome"
        size="icon-small"
        variant="ghost"
        :aria-label="words.newChat"
        @click="actions.onNewChat"
      >
        <Plus :size="18" />
      </Button>
      <Button
        v-if="isWelcome"
        size="icon-small"
        variant="ghost"
        :aria-label="words.searchChats"
        @click="isSearching = true"
      >
        <Search :size="18" />
      </Button>
      <Button
        v-if="history.pagination.canLoadEarlier.value"
        size="small"
        variant="ghost"
        @click="history.pagination.loadEarlier()"
      >
        {{ words.earlier }}
      </Button>
      <Button
        v-if="history.pagination.canLoadLater.value"
        size="small"
        variant="ghost"
        @click="history.pagination.loadLater()"
      >
        {{ words.later }}
      </Button>
      <span v-if="history.error.value" role="alert">{{ history.error.value.message }}</span>
    </div>
    <Agent
      class="agent-tab__conversation"
      :message-focus="history?.focus.value"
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
      <template v-if="history && (isWelcome || isSearching)" #welcome>
        <AgentHistory
          :history="history"
          :agent-title="agentTitle"
          :is-searching="isSearching"
          @menu="actions.onMenu"
          @close="isSearching = false"
        />
      </template>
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
    <AgentHistoryMenu v-if="history" :actions="actions" />
  </div>
</template>

<style scoped>
.agent-tab {
  position: relative;
  display: flex;
  flex-direction: column;
  block-size: 100%;
}

.agent-tab__toolbar {
  display: flex;
  align-items: center;
  padding-inline: var(--numen-gutter);
}

.agent-tab__toolbar--floating {
  position: absolute;
  z-index: 3;
  inset-block-start: 0.6rem;
  inset-inline-end: var(--numen-gutter);
  padding-inline: 0;
}

.agent-tab__conversation {
  flex: 1;
}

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
