<script setup lang="ts">
/**
 * The one field for the 12 recovery words of a restore, the count of the words typed so far, the reason a restore
 * failed, and "Restore", which emits `restore`. While the phone waits for the restore, "Cancel" emits `cancel`.
 */
import { computed } from 'vue'
import { Button, Spinner } from '@numen/ui'
import { IDENTITY_WORDS } from '@/entities/identity'
import { getWordCountNote } from '../lib/readWords'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ text: string; problem: string; isBusy: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'update:text': [text: string]; restore: []; cancel: [] }>()

/* --------------------------------- State ---------------------------------- */
const countNote = computed(() => getWordCountNote(props.text))
const problemId = computed(() =>
  props.problem === IDENTITY_WORDS.invalidWords ? 'invalid-words' : 'restore-problem',
)

/* -------------------------------- Handlers -------------------------------- */
function onInput(event: Event): void {
  if (event.target instanceof HTMLTextAreaElement) emit('update:text', event.target.value)
}
</script>

<template>
  <section class="restore">
    <p class="restore__hint">{{ WORDS.hint }}</p>
    <label class="restore__label">
      <span>{{ WORDS.field }}</span>
      <textarea
        class="restore__field"
        :value="text"
        rows="4"
        autocapitalize="off"
        autocorrect="off"
        :spellcheck="false"
        :disabled="isBusy"
        data-testid="recovery-words"
        @input="onInput"
      />
    </label>
    <p v-if="countNote" class="restore__note">{{ countNote }}</p>
    <p v-if="problem" class="restore__problem" role="alert" :data-testid="problemId">
      {{ problem }}
    </p>
    <div v-if="isBusy" class="restore__waiting">
      <Spinner />
      <span>{{ WORDS.restoring }}</span>
    </div>
    <Button
      class="restore__action"
      :disabled="isBusy"
      data-testid="restore"
      @click="emit('restore')"
    >
      {{ WORDS.restore }}
    </Button>
    <Button
      v-if="isBusy"
      class="restore__action"
      variant="ghost"
      data-testid="cancel-restore"
      @click="emit('cancel')"
    >
      {{ WORDS.cancel }}
    </Button>
  </section>
</template>

<style scoped>
.restore {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.restore__hint,
.restore__note,
.restore__problem {
  margin: 0;
  line-height: var(--numen-line-height-relaxed);
}

.restore__hint,
.restore__note {
  color: var(--numen-hushed);
}

.restore__note {
  font-size: 0.875rem;
}

.restore__problem {
  color: var(--numen-alarm);
}

.restore__label {
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.restore__field {
  box-sizing: border-box;
  inline-size: 100%;
  padding: 0.75rem;
  border: 1px solid var(--numen-field-border);
  border-radius: var(--numen-radius);
  background: var(--numen-field-bg);
  color: var(--numen-ink);
  font-family: var(--numen-font-mono);
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height-relaxed);
  resize: vertical;
}

.restore__action {
  inline-size: 100%;
  min-block-size: 3rem;
}

.restore__waiting {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  color: var(--numen-hushed);
}
</style>
