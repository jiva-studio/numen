<script setup lang="ts">
/**
 * A page of the identity under its own: the new recovery words (`create`) and the kept ones (`words`), each with Save
 * and Copy and the confirmation that they are written down at the foot of the screen; the check of three of them that
 * follows (`check`); and the restore from the 12 words (`restore`). A page has no buttons of its own: its actions float
 * beside Back.
 */
import { computed } from 'vue'
import { PageNote, TextArea, TextField } from '@numen/mobile-ui'
import { RecoveryWordList } from '@/entities/identity'
import { getWordCountNote } from '@/features/identity-restore'
import type { SyncState } from '../../model/useSyncPage'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ page: string; words: readonly string[]; sync: SyncState }>()

/* --------------------------------- State ---------------------------------- */
const { check, notice } = props.sync.recoveryWords
const restore = props.sync.restore
const text = restore.text
const restoreProblem = restore.problem
const countNote = computed(() => getWordCountNote(text.value))
const isWordsPage = computed(() => props.page === 'create' || props.page === 'words')
const createProblem = props.sync.create.problem

/* -------------------------------- Handlers -------------------------------- */
function onType(typed: string): void {
  text.value = typed
}
</script>

<template>
  <template v-if="isWordsPage">
    <PageNote is-intro>{{ WORDS.wordsHint }}</PageNote>
    <RecoveryWordList class="account-subpage__words" :words="words" data-testid="recovery-words" />
    <PageNote align="title">{{ WORDS.nobodyRecovers }}</PageNote>
    <PageNote v-if="page === 'create' && createProblem" tone="alarm" role="alert">{{ createProblem }}</PageNote>
  </template>

  <template v-else-if="page === 'check'">
    <PageNote is-intro>{{ WORDS.checkHint(check.positions.value) }}</PageNote>
    <div class="account-subpage__fields">
      <TextField
        v-for="position in check.positions.value"
        :key="position"
        :model-value="check.entered.value[position] ?? ''"
        :label="WORDS.checkWord(position)"
        :placeholder="WORDS.checkWord(position)"
        :data-testid="`check-word-${position}`"
        @update:model-value="check.setEntered(position, $event)"
      />
    </div>
  </template>

  <template v-else-if="page === 'restore'">
    <PageNote is-intro>{{ WORDS.restoreHint }}</PageNote>
    <TextArea
      :model-value="text"
      :label="WORDS.recoveryWords"
      :placeholder="WORDS.recoveryWords"
      data-testid="restore-words"
      @update:model-value="onType"
    />
    <PageNote v-if="countNote" class="account-subpage__after">{{ countNote }}</PageNote>
    <PageNote v-if="restoreProblem" class="account-subpage__after" tone="alarm" role="alert" data-testid="invalid-words">
      {{ restoreProblem }}
    </PageNote>
  </template>

  <PageNote
    v-if="notice.text && page !== 'restore'"
    class="account-subpage__after"
    :tone="notice.isProblem ? 'alarm' : undefined"
    :role="notice.isProblem ? 'alert' : undefined"
  >
    {{ notice.text }}
  </PageNote>
</template>

<style scoped>
.account-subpage__words {
  margin-block-end: 1.5rem;
}

.account-subpage__fields {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

/* A note under a field sits close to it. */
.account-subpage__after {
  margin-block-start: 0.75rem;
}
</style>
