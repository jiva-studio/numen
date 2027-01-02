<script setup lang="ts">
/** One thing to agree to in a sheet: a checkbox, its words, which wrap, and a quieter line under them. */
import { useId } from 'vue'

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ title: string; detail?: string }>(), { detail: '' })

const isChecked = defineModel<boolean>({ default: false })

/* --------------------------------- State ---------------------------------- */
const id = useId()
</script>

<template>
  <label class="numen check-row">
    <input
      v-model="isChecked"
      type="checkbox"
      class="check-row__box"
      :aria-labelledby="`${id}-title`"
      :aria-describedby="detail ? `${id}-detail` : undefined"
    />
    <span class="check-row__text">
      <span :id="`${id}-title`" class="check-row__title">{{ title }}</span>
      <span v-if="detail" :id="`${id}-detail`" class="check-row__detail" role="status">{{ detail }}</span>
    </span>
  </label>
</template>

<style scoped>
.check-row {
  display: flex;
  gap: var(--numen-sheet-row-pad);
  align-items: center;
  box-sizing: border-box;
  min-block-size: var(--numen-sheet-row-line);
  padding: 0.5rem var(--numen-sheet-row-pad);
  color: var(--numen-ink);
  font-size: var(--numen-phone-text);
  cursor: pointer;
}

.check-row__box {
  flex: none;
  inline-size: 1.25rem;
  block-size: 1.25rem;
  margin: 0;
  accent-color: var(--numen-accent);
}

.check-row__box:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: 0.125rem;
}

.check-row__text {
  flex: 1;
  min-inline-size: 0;
}

.check-row__title,
.check-row__detail {
  display: block;
  overflow-wrap: anywhere;
}

.check-row__detail {
  margin-block-start: 0.125rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}
</style>
