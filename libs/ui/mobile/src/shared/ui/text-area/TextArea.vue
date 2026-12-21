<script setup lang="ts">
/**
 * A box of several lines to type or paste in on a settings page, such as the 12 recovery words. The words wrap, and
 * the phone neither capitalizes, corrects nor spell-checks them.
 */

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ label: string; placeholder?: string; rows?: number }>(), {
  placeholder: '',
  rows: 4,
})

const text = defineModel<string>({ default: '' })
</script>

<template>
  <label class="numen text-area">
    <textarea
      v-model="text"
      class="text-area__input"
      :aria-label="label"
      :placeholder="placeholder"
      :rows="rows"
      autocapitalize="off"
      autocomplete="off"
      autocorrect="off"
      :spellcheck="false"
    />
  </label>
</template>

<style scoped>
.text-area {
  display: flex;
  box-sizing: border-box;
  padding: 0.75rem;
  border: 1px solid var(--numen-rule);
  border-radius: var(--numen-radius-sheet-row);
  background: var(--numen-raised);
  color: var(--numen-ink);
}

.text-area:focus-within {
  border-color: var(--numen-ring);
}

.text-area__input {
  flex: 1;
  min-inline-size: 0;
  padding: 0;
  border: 0;
  outline: none;
  background: transparent;
  color: inherit;
  font: inherit;
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height-relaxed);
  overflow-wrap: anywhere;
  resize: none;
}

.text-area__input::placeholder {
  color: var(--numen-hushed);
}
</style>
