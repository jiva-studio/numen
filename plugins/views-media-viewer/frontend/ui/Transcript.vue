<script setup lang="ts">
/**
 * The transcript under the player, with the time of each line, or an empty-state
 * message when there is none. Clicking a time in the gutter plays from there.
 */
import { computed, ref, useTemplateRef } from 'vue'
import { LoadingIndicator, Menu, measureRect, type MenuItem, type Position } from '@numen/ui'
import { useTranscriptGutter } from '../model/useTranscriptGutter'
import TranscriptText from './TranscriptText.vue'
import { t } from '../lib/t'
import type { TranscriptState } from '../model/transcript'

/* ----------------------------- Props & Emits ------------------------------ */
const props = withDefaults(
  defineProps<{
    state: TranscriptState
    isPlaying?: boolean | undefined
  }>(),
  { isPlaying: undefined },
)

/* --------------------------------- State ---------------------------------- */
const { failure } = props.state.playback.progress
const { note, isLoading, error, isEditable, textItems: items } = props.state.content
const { prose } = props.state.draft
const { timed, hasText } = props.state.lines
const { isStartable } = props.state.options
const times = useTranscriptGutter(props.state, () => props.isPlaying)
const ask = useTemplateRef<HTMLButtonElement>('ask')
/** Where the menu of the handlers opens, under the button, while it is open. */
const anchor = ref<{ at: Position; wide: number } | null>(null)
const handlerItems = computed<readonly MenuItem[]>(() =>
  items.value.map((one) => ({
    id: one.id,
    text: one.title,
    ...(one.detail === undefined ? {} : { detail: one.detail }),
    ...(one.group === undefined ? {} : { group: one.group }),
  })),
)

/* -------------------------------- Handlers -------------------------------- */
function onTranscribe() {
  if (items.value.length < 2) {
    props.state.options.start(items.value[0]?.id).catch(props.state.lifecycle.reportFailure)
    return
  }
  const box = measureRect(ask.value)
  if (box !== undefined) anchor.value = { at: { x: box.left, y: box.bottom }, wide: box.width }
}

function onCloseHandlers() {
  anchor.value = null
}

function onChooseHandler(id: string) {
  onCloseHandlers()
  props.state.options.start(id).catch(props.state.lifecycle.reportFailure)
}

function onUpdateModelValue(text: string) {
  props.state.draft.setProse(text)
}

function onSave() {
  props.state.draft.keep().catch(props.state.lifecycle.reportFailure)
}
</script>

<template>
  <div class="transcript">
    <p v-if="failure" class="transcript__note">
      {{ failure }}
    </p>
    <p v-if="error" role="alert" class="transcript__note">
      {{ error }}
    </p>

    <LoadingIndicator v-if="isLoading" :label="t('media.loading')" />

    <div v-else-if="!hasText" class="transcript__silence">
      <p v-if="!isStartable" class="transcript__note">
        {{ note }}
      </p>
      <button
        v-else
        ref="ask"
        type="button"
        class="transcript__ask"
        :aria-haspopup="items.length > 1 ? 'menu' : undefined"
        :aria-expanded="items.length > 1 ? anchor !== null : undefined"
        @click="onTranscribe"
      >
        {{ t('media.transcribe') }}
      </button>
      <Menu
        v-if="anchor"
        :items="handlerItems"
        :at="anchor.at"
        :asking="anchor.wide"
        :from="ask"
        :name="t('media.transcribe')"
        is-open
        trigger="keyboard"
        @choose="onChooseHandler"
        @dismiss="onCloseHandlers"
      />
    </div>

    <TranscriptText
      v-else
      class="transcript__text"
      :model-value="prose"
      :is-editable="isEditable"
      :label="t('media.transcript')"
      :extensions="timed ? times.extension : []"
      @update:model-value="onUpdateModelValue"
      @save="onSave"
    />
  </div>
</template>

<style scoped>
.transcript {
  --transcript-measure: 46rem;

  display: flex;
  flex-direction: column;
  flex: 1;
  min-block-size: 0;
}

/* An empty transcript centres its note or its Transcribe button. */
.transcript__silence {
  --silence-gap: 1rem;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--silence-gap);
  margin: auto;
  padding: var(--numen-gutter);
  text-align: center;
}

.transcript__ask {
  --ask-padding-block: 0.3rem;
  --ask-padding-inline: 0.9rem;
  flex: none;
  padding: var(--ask-padding-block) var(--ask-padding-inline);
  border: var(--numen-stroke) solid var(--numen-field-border);
  border-radius: var(--numen-radius-field);
  background: var(--numen-field-bg);
  color: inherit;
  font: inherit;
  cursor: pointer;
}

.transcript__ask:hover {
  background: var(--numen-bubble-bg);
}

.transcript .transcript__text {
  --editor-measure: var(--transcript-measure);
  --editor-lead: var(--numen-inset);
  --editor-margin: var(--numen-gutter);

  flex: 1;
  min-block-size: 0;
  isolation: isolate;
  font-size: inherit;
}

.transcript__note {
  flex: none;
  inline-size: 100%;
  max-inline-size: var(--transcript-measure);
  margin: 0;
  padding: var(--numen-gutter) var(--numen-gutter) 0;
  color: var(--numen-hushed);
}
</style>
