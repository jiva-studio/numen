<script setup lang="ts">
/**
 * What a screen says when it has nothing to show: an icon, a title, a hint and one action, centred in the space it is
 * given, as Plex says it of an empty vault. Without an icon, a hint or an action it is the quiet line of a search that
 * found nothing.
 */
import { Plus } from '@lucide/vue'

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ title: string; hint?: string; actionLabel?: string }>(), {
  hint: '',
  actionLabel: '',
})

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ act: [] }>()

/* -------------------------------- Handlers -------------------------------- */
function onAct(): void {
  emit('act')
}
</script>

<template>
  <div class="numen empty-state" :class="{ 'empty-state--quiet': !hint && !actionLabel }">
    <span v-if="$slots['icon']" class="empty-state__icon" aria-hidden="true">
      <slot name="icon" />
    </span>
    <p class="empty-state__title">{{ title }}</p>
    <p v-if="hint" class="empty-state__hint">{{ hint }}</p>
    <button v-if="actionLabel" type="button" class="empty-state__action" @click="onAct">
      <Plus class="empty-state__plus" aria-hidden="true" />
      {{ actionLabel }}
    </button>
  </div>
</template>

<style scoped>
.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.5rem;
  box-sizing: border-box;
  min-block-size: 100%;
  padding: 2rem 1.5rem;
  font-size: var(--numen-phone-text);
  text-align: center;
}

.empty-state__icon {
  display: grid;
  margin-block-end: 0.5rem;
  color: var(--numen-hushed);
}

.empty-state__icon :slotted(svg) {
  inline-size: 4rem;
  block-size: 4rem;
  stroke-width: 1.5;
}

.empty-state__title {
  margin: 0;
  color: var(--numen-ink);
  font-weight: var(--numen-weight-semibold);
  overflow-wrap: anywhere;
}

.empty-state--quiet .empty-state__title {
  color: var(--numen-hushed);
  font-weight: var(--numen-weight-regular);
}

.empty-state__hint {
  margin: 0;
  color: var(--numen-hushed);
  line-height: var(--numen-line-height-relaxed);
  overflow-wrap: anywhere;
}

/* Create note reads as a link: accent text and no box. The padding keeps a hit area a finger can take. */
.empty-state__action {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  min-block-size: 2.75rem;
  padding: 0 0.75rem;
  border: 0;
  border-radius: var(--numen-radius-field);
  background: none;
  color: var(--numen-accent);
  font: inherit;
  font-weight: var(--numen-weight-medium);
  cursor: pointer;
}

.empty-state__action:hover {
  text-decoration: underline;
}

.empty-state__action:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
}

.empty-state__plus {
  inline-size: 0.875rem;
  block-size: 0.875rem;
  stroke-width: 1.875;
}
</style>
