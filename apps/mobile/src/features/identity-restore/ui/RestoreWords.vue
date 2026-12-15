<script setup lang="ts">
/**
 * The one field for the 12 recovery words of a restore, the count of the words typed so far, the reason a restore
 * failed, and "Restore", which emits `restore`. While the phone waits for the restore, "Cancel" emits `cancel`.
 */
import { computed } from 'vue'
import { IonButton, IonSpinner, IonTextarea, type TextareaCustomEvent } from '@ionic/vue'
import { IDENTITY_WORDS } from '@/entities/identity'
import { getWordCountNote } from '../lib/readWords'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ text: string; problem: string; isBusy: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'update:text': [text: string]; restore: []; cancel: [] }>()

/* --------------------------------- State ---------------------------------- */
const countNote = computed(() => getWordCountNote(props.text))
const problemId = computed(() => (props.problem === IDENTITY_WORDS.invalidWords ? 'invalid-words' : 'restore-problem'))

/* -------------------------------- Handlers -------------------------------- */
function onInput(event: TextareaCustomEvent): void {
  emit('update:text', event.detail.value ?? '')
}
</script>

<template>
  <section class="restore">
    <p class="restore__hint">{{ WORDS.hint }}</p>
    <IonTextarea
      class="restore__field"
      fill="outline"
      label-placement="stacked"
      :label="WORDS.field"
      :value="text"
      :auto-grow="true"
      :rows="4"
      autocapitalize="off"
      autocorrect="off"
      :spellcheck="false"
      :disabled="isBusy"
      data-testid="recovery-words"
      @ion-input="onInput"
    />
    <p v-if="countNote" class="restore__note">{{ countNote }}</p>
    <p v-if="problem" class="restore__problem" role="alert" :data-testid="problemId">{{ problem }}</p>
    <div v-if="isBusy" class="restore__waiting">
      <IonSpinner name="crescent" />
      <span>{{ WORDS.restoring }}</span>
    </div>
    <IonButton expand="block" :disabled="isBusy" data-testid="restore" @click="emit('restore')">
      {{ WORDS.restore }}
    </IonButton>
    <IonButton v-if="isBusy" expand="block" fill="clear" data-testid="cancel-restore" @click="emit('cancel')">
      {{ WORDS.cancel }}
    </IonButton>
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
  color: var(--numen-text-2);
}

.restore__note {
  font-size: 0.875rem;
}

.restore__problem {
  color: var(--numen-alarm);
}

.restore__field {
  font-family: var(--numen-font-mono);
}

.restore__waiting {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  color: var(--numen-text-2);
}
</style>
