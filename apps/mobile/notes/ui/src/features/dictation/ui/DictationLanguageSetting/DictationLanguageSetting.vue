<script setup lang="ts">
import {
  DICTATION_LANGUAGES,
  readDictationLanguage,
  type DictationLanguage,
} from '../../lib/language'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ language: DictationLanguage; isBusy: boolean; error: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ select: [language: DictationLanguage] }>()

/* -------------------------------- Handlers -------------------------------- */
function onChange(event: Event): void {
  const field = event.currentTarget as HTMLSelectElement
  const language = readDictationLanguage(field.value)
  field.value = props.language
  emit('select', language)
}
</script>

<template>
  <section class="dictation-language">
    <label class="dictation-language__row">
      <span>{{ WORDS.language }}</span>
      <select :value="language" :disabled="isBusy" @change="onChange">
        <option value="auto">{{ WORDS.languageAuto }}</option>
        <option v-for="[code, name] in DICTATION_LANGUAGES" :key="code" :value="code">
          {{ name }}
        </option>
      </select>
    </label>
    <p v-if="error" class="dictation-language__error" role="alert">{{ error }}</p>
  </section>
</template>

<style scoped>
.dictation-language {
  max-inline-size: 36rem;
  margin: 0 auto 1.5rem;
}

.dictation-language__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding: 0.5rem 1rem;
  border-radius: var(--numen-radius);
  background: var(--numen-field-bg);
}

.dictation-language__row select {
  min-inline-size: 0;
  max-inline-size: 60%;
  min-block-size: 2.75rem;
  border: 0;
  background: var(--numen-field-bg);
  color: var(--numen-ink);
  font: inherit;
}

.dictation-language__error {
  color: var(--numen-alarm);
}
</style>
