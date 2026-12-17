<script setup lang="ts">
/** The 12 recovery words, numbered, in two columns: 1 to 6, then 7 to 12. */

/* --------------------------------- Props ---------------------------------- */
defineProps<{ words: readonly string[] }>()
</script>

<template>
  <ol class="word-list">
    <li
      v-for="(word, index) in words"
      :key="index"
      class="word-list__item"
      data-testid="recovery-word"
    >
      <span class="word-list__number">{{ index + 1 }}</span>
      <span class="word-list__word">{{ word }}</span>
    </li>
  </ol>
</template>

<style scoped>
.word-list {
  display: grid;
  grid-template-columns: 1fr 1fr;
  grid-template-rows: repeat(6, auto);
  grid-auto-flow: column;
  gap: 0.5rem 1rem;
  margin: 0;
  padding: 0;
  list-style: none;
}

.word-list__item {
  display: flex;
  align-items: baseline;
  gap: 0.625rem;
  min-block-size: 3rem;
  padding: 0.75rem 0.875rem;
  border-radius: var(--numen-radius);
  background: var(--numen-field-bg);
  box-sizing: border-box;
}

.word-list__number {
  min-inline-size: 1.25rem;
  color: var(--numen-text-3);
  font-size: 0.875rem;
  font-variant-numeric: tabular-nums;
  text-align: end;
}

.word-list__word {
  color: var(--numen-ink);
  font-family: var(--numen-font-mono);
  font-size: 1.0625rem;
  font-weight: var(--numen-weight-medium);
}
</style>
