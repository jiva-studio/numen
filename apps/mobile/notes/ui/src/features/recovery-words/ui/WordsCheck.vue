<script setup lang="ts">
/**
 * The check of three recovery words: a field for each position asked, "Back" to the words and "Continue", which emits
 * `confirm`. A field whose word is wrong is marked.
 */
import { computed } from 'vue'
import { Button } from '@numen/ui'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  positions: readonly number[]
  entered: Readonly<Record<number, string>>
  wrong: readonly number[]
  isBusy: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'set-entered': [position: number, word: string]; back: []; confirm: [] }>()

/* --------------------------------- State ---------------------------------- */
const hint = computed(() => WORDS.checkHint(props.positions))
const fields = computed(() =>
  props.positions.map((position) => ({
    position,
    label: WORDS.checkWord(position),
    value: props.entered[position] ?? '',
    isWrong: props.wrong.includes(position),
    invalid: String(props.wrong.includes(position)),
  })),
)

/* -------------------------------- Handlers -------------------------------- */
function onInput(position: number, event: Event): void {
  if (event.target instanceof HTMLInputElement) emit('set-entered', position, event.target.value)
}
</script>

<template>
  <form class="words-check" @submit.prevent="emit('confirm')">
    <h2 class="words-check__title">{{ WORDS.checkTitle }}</h2>
    <p class="words-check__hint">{{ hint }}</p>
    <label v-for="field in fields" :key="field.position" class="words-check__field">
      <span class="words-check__label">{{ field.label }}</span>
      <input
        class="words-check__input"
        :class="{ 'words-check__input--wrong': field.isWrong }"
        :value="field.value"
        :aria-invalid="field.invalid"
        autocapitalize="none"
        autocomplete="off"
        autocorrect="off"
        spellcheck="false"
        data-testid="check-word"
        :data-position="field.position"
        @input="onInput(field.position, $event)"
      />
    </label>
    <div class="words-check__actions">
      <Button
        type="button"
        class="words-check__action"
        variant="outline"
        data-testid="check-back"
        @click="emit('back')"
      >
        {{ WORDS.back }}
      </Button>
      <Button
        type="submit"
        class="words-check__action"
        :disabled="isBusy"
        data-testid="check-continue"
      >
        {{ WORDS.continue }}
      </Button>
    </div>
  </form>
</template>

<style scoped>
.words-check {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.words-check__title {
  margin: 0;
  font-size: 1.0625rem;
  font-weight: var(--numen-weight-semibold);
}

.words-check__hint {
  margin: 0;
  color: var(--numen-hushed);
  line-height: var(--numen-line-height-relaxed);
}

.words-check__field {
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
}

.words-check__label {
  color: var(--numen-hushed);
  font-size: 0.8125rem;
}

.words-check__input {
  box-sizing: border-box;
  inline-size: 100%;
  min-block-size: 3rem;
  padding: 0 1rem;
  border: 1px solid var(--numen-rule);
  border-radius: var(--numen-radius);
  background: var(--numen-field-bg);
  color: var(--numen-ink);
  font: inherit;
}

.words-check__input:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
}

.words-check__input--wrong {
  border-color: var(--numen-alarm);
}

.words-check__actions {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 0.75rem;
}

.words-check__action {
  inline-size: 100%;
  min-block-size: 3rem;
}
</style>
