<script setup lang="ts">
/**
 * A page of settings on a phone: its heading and the groups the caller draws under it, with room kept at the foot for
 * the floating buttons the screen lays over every page (see PageFoot).
 */

/* --------------------------------- Props ---------------------------------- */
defineProps<{ heading: string }>()
</script>

<template>
  <div class="numen settings-page">
    <div class="settings-page__scroll">
      <h1 class="settings-page__title">{{ heading }}</h1>
      <slot />
    </div>
    <slot name="sheet" />
  </div>
</template>

<style scoped>
.settings-page {
  position: relative;
  block-size: 100%;
  overflow: hidden;
  background: var(--numen-surface);
  color: var(--numen-ink);
  font-family: var(--numen-font-sans);
}

.settings-page__scroll {
  box-sizing: border-box;
  block-size: 100%;
  overflow-y: auto;
  padding: 4rem 1.25rem calc(var(--numen-float-above) + 2rem);
}

.settings-page__title {
  margin: 0 0.25rem 1.5rem;
  font-size: var(--numen-phone-title);
  font-weight: var(--numen-weight-bold);
  letter-spacing: var(--numen-tracking-tighter);
}
</style>
