<script setup lang="ts">
/**
 * The sheet that sends feedback: a comment, the whole conversation when the person adds it, and what will be sent.
 * Nothing is sent before Send. A send that failed leaves the sheet open with the reason.
 */
import { computed } from 'vue'
import { ActionSheet, CheckRow, SheetStatus, TextArea } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import { getSentParts, getSheetTitle } from '../../lib/sentParts'
import { FEEDBACK_LIMITS } from '../../lib/feedback'
import type { FeedbackForm } from '../../model/createFeedbackForm'
import SentParts from './SentParts.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ form: FeedbackForm }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: [] }>()

/* --------------------------------- State ---------------------------------- */
// A character of a text takes at most three bytes of UTF-8 for each unit the field counts.
const MAX_COMMENT = Math.floor(FEEDBACK_LIMITS.comment / 3)

// The sheet stays open after Send until the feedback is stored: the caller takes the form away.
const isOpen = computed({ get: () => true, set: () => undefined })
const fields = computed(() => props.form.fields)
const parts = computed(() => getSentParts(props.form))
const trimmedText = computed(() =>
  fields.value.hasConversation && props.form.status.isTrimmed ? t('feedback.trimmed') : '',
)
</script>

<template>
  <ActionSheet
    v-model:open="isOpen"
    :title="getSheetTitle(form.rating)"
    :items="[]"
    :cancel-label="t('common.cancel')"
    :done-label="form.status.isSending ? t('feedback.sending') : t('feedback.send')"
    @done="form.send"
    @cancel="emit('close')"
  >
    <SheetStatus
      v-if="form.status.failure"
      :title="form.status.failure.title"
      :detail="form.status.failure.reason"
    />
    <TextArea
      v-model="fields.comment"
      :label="t('feedback.comment')"
      :placeholder="t('feedback.comment')"
      :rows="3"
      :max-length="MAX_COMMENT"
      is-prose
    />
    <CheckRow
      v-model="fields.hasConversation"
      :title="t('feedback.addConversation')"
      :detail="trimmedText"
    />
    <SentParts :parts="parts" />
  </ActionSheet>
</template>
