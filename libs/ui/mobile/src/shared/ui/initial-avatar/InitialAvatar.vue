<script setup lang="ts">
/**
 * A round mark holding one letter on one of the eight label hues. An outlined
 * avatar is drawn in a dashed line with no fill, for something that is not
 * here yet. It is a picture: whatever holds it carries the name.
 */
import type { AvatarSize, Hue } from './InitialAvatar.types'

withDefaults(
  defineProps<{
    initial: string
    hue: Hue
    size?: AvatarSize
    isOutlined?: boolean
  }>(),
  { size: 'bar', isOutlined: false },
)
</script>

<template>
  <span
    class="numen initial-avatar"
    :class="[
      `initial-avatar--${size}`,
      isOutlined ? 'initial-avatar--outlined' : `initial-avatar--hue-${hue}`,
    ]"
    aria-hidden="true"
  >
    {{ initial }}
  </span>
</template>

<style scoped>
.initial-avatar {
  display: inline-grid;
  flex: none;
  place-items: center;
  border-radius: var(--numen-radius-pill);
  color: var(--numen-surface);
  font-weight: var(--numen-weight-bold);
  line-height: var(--numen-line-height-none);
  user-select: none;
}

.initial-avatar--bar {
  inline-size: 2.5rem;
  block-size: 2.5rem;
  font-size: 0.9375rem;
}

.initial-avatar--row {
  inline-size: var(--numen-sheet-lead);
  block-size: var(--numen-sheet-lead);
  font-size: var(--numen-phone-text);
}

.initial-avatar--outlined {
  border: 0.09375rem dashed var(--numen-hushed);
  color: var(--numen-hushed);
}

.initial-avatar--hue-1 {
  background: var(--numen-tag-1);
}
.initial-avatar--hue-2 {
  background: var(--numen-tag-2);
}
.initial-avatar--hue-3 {
  background: var(--numen-tag-3);
}
.initial-avatar--hue-4 {
  background: var(--numen-tag-4);
}
.initial-avatar--hue-5 {
  background: var(--numen-tag-5);
}
.initial-avatar--hue-6 {
  background: var(--numen-tag-6);
}
.initial-avatar--hue-7 {
  background: var(--numen-tag-7);
}
.initial-avatar--hue-8 {
  background: var(--numen-tag-8);
}
</style>
