<script setup lang="ts">
/**
 * A line to type in on a settings page or in a sheet: a name to give, or words to find, with a magnifier then. The
 * return key is passed on; a name suggested in it can be selected when the line takes focus, so typing replaces it.
 */
import { Search } from '@lucide/vue'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{ label: string; placeholder?: string; isSearch?: boolean; isSelectedOnFocus?: boolean }>(),
  { placeholder: '', isSearch: false, isSelectedOnFocus: false },
)

const text = defineModel<string>({ default: '' })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ enter: [] }>()

/* -------------------------------- Handlers -------------------------------- */
function onFocus(event: FocusEvent): void {
  if (props.isSelectedOnFocus && event.target instanceof HTMLInputElement) event.target.select()
}
</script>

<template>
  <label class="numen text-field">
    <Search v-if="isSearch" class="text-field__icon" :size="18" aria-hidden="true" />
    <input
      v-model="text"
      class="text-field__input"
      :type="isSearch ? 'search' : 'text'"
      :aria-label="label"
      :placeholder="placeholder"
      :enterkeyhint="isSearch ? 'search' : 'done'"
      @focus="onFocus"
      @keydown.enter.prevent="emit('enter')"
    />
  </label>
</template>

<style scoped>
.text-field {
  display: flex;
  gap: 0.5rem;
  align-items: center;
  box-sizing: border-box;
  min-block-size: 2.75rem;
  padding-inline: 0.75rem;
  border: 1px solid var(--numen-rule);
  border-radius: var(--numen-radius-sheet-row);
  background: var(--numen-raised);
  color: var(--numen-ink);
}

.text-field:focus-within {
  border-color: var(--numen-ring);
}

.text-field__icon {
  flex: none;
  color: var(--numen-hushed);
}

.text-field__input {
  flex: 1;
  min-inline-size: 0;
  border: 0;
  outline: none;
  background: transparent;
  color: inherit;
  font: inherit;
  font-size: var(--numen-phone-text);
}

.text-field__input::placeholder {
  color: var(--numen-hushed);
}
</style>
