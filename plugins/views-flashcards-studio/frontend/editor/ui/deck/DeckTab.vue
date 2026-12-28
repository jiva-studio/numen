<script setup lang="ts">
/**
 * Displays flashcard deck editor in grid view and handles deck management gestures.
 */
import { computed } from 'vue'
import {
  getBlanks as cardBlanks,
  getDeclaredFields as cardFields,
  type InsertionPoint,
} from '../../../lib/cards'
import { DeckEditor } from '../cards/deck-editor'
import FileStatePrompt from '../FileStatePrompt.vue'
import DeckScheduleBar from './DeckScheduleBar.vue'
import { useUnfinishedChange } from '../../model/cards/useUnfinishedChange'
import { t } from '../../../lib/t'
import type { DeckTabState } from '../../../lib/tabs'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{ state: DeckTabState }>()

/* --------------------------------- State ---------------------------------- */
const { data, schedule } = props.state

/** Validation errors against cards as reported by deck marks. */
const validationErrors = computed(() => ({
  at: data.marks.value.at,
  ['under']: data.marks.value.bySection,
}))

/* --------------------------------- Hooks ---------------------------------- */
const changeListeners = useUnfinishedChange(props.state.file.setChanging)

/* -------------------------------- Handlers -------------------------------- */
function onChooseSchedule(path: string) {
  schedule.setSchedule(path)
}

function onAddCard(cardModel: string, section: string | null) {
  props.state.actions.addCard(cardModel, buildBlankCard(cardModel), section)
}

function onRemoveCard(id: string) {
  props.state.actions.removeCard(id)
}

function onMoveCard(id: string, target: InsertionPoint) {
  props.state.actions.moveCard(id, target)
}

function onWriteCard(...[id, field, index, text]: [string, string, number, string]) {
  props.state.actions.writeCardField(id, field, index, text)
}

function onAddSection(name: string) {
  props.state.actions.addSection(name)
}

function onRenameSection(id: string, name: string) {
  props.state.actions.renameSection(id, name)
}

function onRemoveSection(id: string) {
  props.state.actions.removeSection(id)
}

function onKeep() {
  props.state.file.keepMine()
}

function onTake() {
  props.state.file.takeFile()
}

/* -------------------------------- Helpers --------------------------------- */
function buildBlankCard(cardModel: string) {
  return cardBlanks(
    cardFields(data.cardModels.value.find((one) => one.name === cardModel)?.fields ?? []),
  )
}
</script>

<template>
  <div class="deck-tab">
    <FileStatePrompt
      :error-message="data.errorMessage.value"
      :is-gone="data.buffer.value.status === 'gone'"
      :has-unsaved-text="data.buffer.value.hasUnsavedText"
      @keep="onKeep"
      @take="onTake"
    />

    <ul v-if="data.marks.value.whole.length" class="caution wrong" :aria-label="t('file.problems')">
      <li v-for="(text, at) in data.marks.value.whole" :key="at">{{ text }}</li>
    </ul>

    <DeckScheduleBar
      :scheduled="schedule.scheduled.value"
      :choices="schedule.choices.value"
      @choose="onChooseSchedule"
    />

    <!-- The editor takes no input until the file is read. -->
    <fieldset class="deck-tab__body" :disabled="!data.isRead.value" v-on="changeListeners">
      <DeckEditor
        class="deck-tab__grid"
        :cards="data.deckCards.value"
        :sections="data.sections.value"
        :card-models="data.cardModels.value"
        :name="t('deck.name')"
        :wrong="validationErrors"
        @add="onAddCard"
        @remove="onRemoveCard"
        @move="onMoveCard"
        @write="onWriteCard"
        @add-section="onAddSection"
        @rename-section="onRenameSection"
        @remove-section="onRemoveSection"
      />
    </fieldset>
  </div>
</template>

<style scoped>
.deck-tab {
  display: flex;
  flex-direction: column;
  block-size: 100%;
  min-block-size: 0;
}

.deck-tab__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-block-size: 0;
  min-inline-size: 0;
  margin: 0;
  padding: 0;
  border: 0;
}

.deck-tab__grid {
  flex: 1;
  min-block-size: 0;
}

.wrong {
  --wrong-padding-inline-start: 1.1rem;
  margin: 0;
  padding-inline-start: var(--wrong-padding-inline-start);
  list-style: disc;
}
</style>
