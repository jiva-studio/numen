<script setup lang="ts">
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ isSimple: boolean; isBusy: boolean; error: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ select: [isSimple: boolean] }>()

/* -------------------------------- Handlers -------------------------------- */
function onChange(event: Event): void {
  const field = event.currentTarget as HTMLSelectElement
  const isSimple = field.value === 'simple'
  field.value = props.isSimple ? 'simple' : 'standard'
  emit('select', isSimple)
}
</script>

<template>
  <section class="tab-transition-setting">
    <label class="tab-transition-setting__row">
      <span>{{ WORDS.title }}</span>
      <select :value="isSimple ? 'simple' : 'standard'" :disabled="isBusy" @change="onChange">
        <option value="standard">{{ WORDS.standard }}</option>
        <option value="simple">{{ WORDS.simple }}</option>
      </select>
    </label>
    <p v-if="error" class="tab-transition-setting__error" role="alert">{{ error }}</p>
  </section>
</template>

<style scoped>
.tab-transition-setting {
  max-inline-size: 36rem;
  margin: 0 auto 1.5rem;
}

.tab-transition-setting__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding: 0.5rem 1rem;
  border-radius: var(--numen-radius);
  background: var(--numen-field-bg);
}

.tab-transition-setting__row select {
  min-block-size: 2.75rem;
  border: 0;
  background: var(--numen-field-bg);
  color: var(--numen-ink);
  font: inherit;
}

.tab-transition-setting__error {
  color: var(--numen-alarm);
}
</style>
