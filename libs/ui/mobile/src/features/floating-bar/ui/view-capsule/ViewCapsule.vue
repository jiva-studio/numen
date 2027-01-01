<script setup lang="ts">
/**
 * The capsule of a floating bar: an avatar button, then
 * one button per view, with a marker that slides under the current view. The
 * capsule is navigation: the current view is the current page.
 */
import { computed } from 'vue'
import { InitialAvatar } from '@/shared/ui/initial-avatar'
import { getMarkerOffset } from '../../lib/layout'
import type { BarAvatar, BarView } from '../../types'

const props = defineProps<{
  views: readonly BarView[]
  avatar: BarAvatar
  label: string
}>()

const view = defineModel<string>({ default: '' })

const emit = defineEmits<{ open: []; choose: [id: string] }>()

const markerOffset = computed(() => {
  const index = props.views.findIndex((one) => one.id === view.value)
  return index < 0 ? null : getMarkerOffset(index)
})

function onOpen(): void {
  emit('open')
}

function onChoose(id: string): void {
  emit('choose', id)
  view.value = id
}
</script>

<template>
  <nav class="numen view-capsule glass-numen" :aria-label="label">
    <span
      v-if="markerOffset"
      class="view-capsule__marker"
      :style="{ insetInlineStart: markerOffset }"
      aria-hidden="true"
    />
    <button type="button" class="view-capsule__button" :aria-label="avatar.label" @click="onOpen">
      <InitialAvatar class="view-capsule__avatar" :initial="avatar.initial" :hue="avatar.hue" />
    </button>
    <button
      v-for="one in views"
      :key="one.id"
      type="button"
      class="view-capsule__button view-capsule__view"
      :class="{ 'view-capsule__view--current': one.id === view }"
      :aria-label="one.label"
      :aria-current="one.id === view ? 'page' : undefined"
      @click="onChoose(one.id)"
    >
      <component :is="one.icon" :size="24" aria-hidden="true" />
    </button>
  </nav>
</template>

<style scoped>
.view-capsule {
  position: relative;
  display: inline-flex;
  gap: 0.25rem;
  box-sizing: border-box;
  block-size: var(--numen-float-size);
  padding: 0.25rem;
  border-radius: var(--numen-radius-pill);
}

.view-capsule__marker {
  position: absolute;
  inset-block-start: 0.375rem;
  inline-size: 2.75rem;
  block-size: 2.75rem;
  margin-inline-start: 0.125rem;
  border-radius: var(--numen-radius-pill);
  background: var(--numen-selection);
  transition: inset-inline-start var(--numen-motion-marker) var(--numen-easing);
}

.view-capsule__button {
  position: relative;
  display: grid;
  place-items: center;
  inline-size: 3rem;
  block-size: 3rem;
  padding: 0;
  border: 0;
  border-radius: var(--numen-radius-pill);
  background: transparent;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.view-capsule__avatar {
  inline-size: 2.75rem;
  block-size: 2.75rem;
  font-size: 1.125rem;
}

.view-capsule__button:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}

.view-capsule__view {
  color: var(--numen-hushed);
  transition: color var(--numen-motion) ease;
}

.view-capsule__view--current {
  color: var(--numen-accent);
}

@media (prefers-reduced-motion: reduce) {
  .view-capsule__marker,
  .view-capsule__view {
    transition: none;
  }
}
</style>
