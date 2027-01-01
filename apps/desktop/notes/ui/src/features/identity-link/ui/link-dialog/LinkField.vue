<script setup lang="ts">
/** A labelled input in the style of the fields of the identity dialogs, with room at its right for a button. */
import { useId } from 'vue'
import { FieldMessage } from '@numen/ui'
import type { LinkFieldProps } from './LinkField.types'

/* ----------------------------- Props & Emits ------------------------------ */
defineProps<LinkFieldProps>()

const emit = defineEmits<{ (e: 'update:modelValue', value: string): void }>()

/* --------------------------------- State ---------------------------------- */
const inputId = useId()
const messageId = useId()

/* -------------------------------- Handlers -------------------------------- */
function onInput(event: Event): void {
  emit('update:modelValue', (event.target as HTMLInputElement | null)?.value ?? '')
}
</script>

<template>
  <div class="link-field">
    <label v-if="!isLabelHidden" class="link-field__label" :for="inputId">{{ label }}</label>
    <div class="link-field__row">
      <input
        :id="inputId"
        :aria-label="isLabelHidden ? label : undefined"
        :aria-invalid="problem ? true : undefined"
        :aria-describedby="problem ? messageId : undefined"
        class="link-field__input"
        :class="{ 'link-field__input--mono': isMono }"
        type="text"
        autocomplete="off"
        autocapitalize="off"
        spellcheck="false"
        :readonly="isReadonly"
        :tabindex="isReadonly ? -1 : undefined"
        :inputmode="inputmode"
        :maxlength="maxlength"
        :value="modelValue"
        @input="onInput"
      />
      <slot />
    </div>
    <FieldMessage :id="messageId" :text="problem ?? ''" is-error />
  </div>
</template>

<style scoped>
.link-field {
  display: flex;
  flex-direction: column;
  gap: var(--numen-card-inset);
}

.link-field__row {
  display: flex;
  align-items: center;
  gap: var(--numen-inset);
}

.link-field__label {
  color: var(--numen-hushed);
}

.link-field__input {
  box-sizing: border-box;
  appearance: none;
  flex: 1 1 auto;
  inline-size: 100%;
  min-inline-size: 0;
  margin: 0;
  padding: 0.5rem 0.75rem;
  border: var(--numen-stroke) solid var(--numen-field-border);
  border-radius: var(--numen-radius);
  background-color: var(--numen-field-bg);
  color: var(--numen-ink);
  font: inherit;
  text-overflow: ellipsis;
}

.link-field__input--mono {
  font-family: var(--numen-font-mono);
}

.link-field__input:focus {
  outline: var(--numen-stroke) solid var(--numen-accent);
}

.link-field__input[aria-invalid='true'] {
  border-color: var(--numen-alarm);
}
</style>
