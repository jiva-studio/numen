<script setup lang="ts">
/** The first line of a permission card: its question, and the button of the policy, which wraps under a long one. */
/* --------------------------------- Props ---------------------------------- */
defineProps<{ title: string; policyLabel: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'open-policy': [] }>()
</script>

<template>
  <header class="permission-head">
    <span class="permission-head__title">{{ title }}</span>
    <button type="button" class="permission-head__policy" @click="emit('open-policy')">
      <span class="permission-head__badge">{{ policyLabel }}</span>
    </button>
  </header>
</template>

<style scoped>
.permission-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  column-gap: 0.5rem;
  padding: 0.5rem 0.75rem 0 1.125rem;
}

.permission-head__title {
  flex: 1 0 auto;
  max-inline-size: 100%;
  font-weight: var(--numen-weight-semibold);
}

.permission-head__policy:active .permission-head__badge {
  background-image: var(--numen-press-layer);
}

.permission-head__policy:focus-visible {
  outline: none;
}

.permission-head__policy:focus-visible .permission-head__badge {
  outline: var(--numen-ring-width) solid var(--numen-ring);
}

/* The press area is a thumb high; the badge inside it is not. */
.permission-head__policy {
  display: flex;
  align-items: center;
  min-block-size: 2.75rem;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--numen-ink);
  font: inherit;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.permission-head__badge {
  padding: 0.25rem 0.75rem;
  border-radius: var(--numen-radius-pill);
  background: var(--numen-bubble-bg);
  font-size: 0.875em;
  font-weight: var(--numen-weight-semibold);
}
</style>
