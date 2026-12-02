<script setup lang="ts">
/**
 * A text file in a tab: its text in a plain editor, saved as it is typed, and a bar that says why
 * saving paused or failed.
 */
import { computed, useTemplateRef } from 'vue'
import { Button } from '@numen/ui'
import type { ReaderTabState } from '@numen/plugin-sdk'
import { FAILURE_WORDS, WORDS } from '../../words'
import { useTextTab, type TextEditorDeps } from '../model/useTextTab'

const props = defineProps<{
  readonly state: ReaderTabState
  readonly deps: TextEditorDeps
}>()

const host = useTemplateRef<HTMLElement>('host')
const file = useTextTab(props.state.path, props.deps, host)
const failureText = computed(() => (file.failure.value ? FAILURE_WORDS[file.failure.value] : ''))

function onKeep() {
  file.keepMine().catch(() => undefined)
}

function onTake() {
  file.takeFile().catch(() => undefined)
}
</script>

<template>
  <div class="text-editor">
    <div v-if="file.conflict.value" class="caution" role="alert">
      <span class="caution__text">{{ WORDS[file.conflict.value] }}</span>
      <Button size="small" @click="onKeep">
        {{ file.conflict.value === 'gone' ? WORDS.makeAgain : WORDS.keep }}
      </Button>
      <Button v-if="file.conflict.value === 'stale'" variant="outline" size="small" @click="onTake">
        {{ WORDS.take }}
      </Button>
    </div>
    <div v-else-if="failureText" class="caution" role="alert">
      <span class="caution__text">{{ failureText }}</span>
    </div>
    <div ref="host" class="text-editor__pane" />
  </div>
</template>

<style scoped>
.text-editor {
  display: flex;
  flex-direction: column;
  block-size: 100%;
  min-block-size: 0;
}

.caution {
  --caution-gap: 0.5rem;
  --caution-pad-block: 0.4rem;
  --caution-pad-inline: 1rem;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--caution-gap);
  margin: 0;
  padding: var(--caution-pad-block) var(--caution-pad-inline);
  font-family: var(--numen-font-sans);
  font-size: var(--numen-text-2);
  background-color: var(--numen-caution-bg);
  color: var(--numen-caution-fg);
  overflow-wrap: break-word;
}

.caution__text {
  flex: 1;
}

.text-editor__pane {
  flex: 1;
  min-block-size: 0;
  overflow: auto;
}
</style>
