<script setup lang="ts">
/**
 * What a screen says when it has nothing to show: an icon, a title, a hint and one action, centred in the space it is
 * given, as Plex says it of an empty vault. Without an icon, a hint or an action it is the quiet line of a search that
 * found nothing.
 */
import { Plus } from '@lucide/vue'
import { Button } from '@numen/ui'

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
    <Button v-if="actionLabel" class="empty-state__action" @click="onAct">
      <Plus class="empty-state__plus" aria-hidden="true" />
      {{ actionLabel }}
    </Button>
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

.empty-state__icon :deep(svg) {
  inline-size: 2.5rem;
  block-size: 2.5rem;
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

/* The plus has room inside its own box, so the side before it takes less padding to look even with the side after
   the text. */
.empty-state__action {
  min-block-size: 2.75rem;
  margin-block-start: 0.75rem;
  padding-inline-start: 0.625rem;
}

.empty-state__plus {
  inline-size: 1rem;
  block-size: 1rem;
  stroke-width: 1.875;
}
</style>
