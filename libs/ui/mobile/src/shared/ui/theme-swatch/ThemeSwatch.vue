<script setup lang="ts">
/**
 * A small picture of a theme: its ground, a line of its text and a dot of its accent, drawn with the tokens in force
 * on its element. A caller shows another theme by giving the swatch that theme's tokens, scoped to it.
 */
</script>

<template>
  <span class="numen theme-swatch" aria-hidden="true">
    <span class="theme-swatch__ink" />
    <span class="theme-swatch__accent" />
  </span>
</template>

<style scoped>
.theme-swatch {
  display: inline-flex;
  flex: none;
  gap: 0.25rem;
  align-items: center;
  box-sizing: border-box;
  inline-size: 2.25rem;
  block-size: 1.75rem;
  padding-inline: 0.375rem;
  border: 1px solid var(--numen-rule);
  border-radius: 0.5rem;
  background: var(--numen-surface);
  color-scheme: inherit;
}

.theme-swatch__ink {
  flex: 1;
  block-size: 0.1875rem;
  border-radius: var(--numen-radius-pill);
  background: var(--numen-ink);
}

.theme-swatch__accent {
  flex: none;
  inline-size: 0.5rem;
  block-size: 0.5rem;
  border-radius: 50%;
  background: var(--numen-accent);
}
</style>
