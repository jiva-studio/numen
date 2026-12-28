<script setup lang="ts">
/**
 * The card a message field stands in: an empty surface with the border, the corners and the shadow, and over it a box
 * with the content. The field sets `--closing` on its root, and by it the surface becomes the ground of the agent
 * button while the content goes down with it and fades out.
 */
import { useTemplateRef } from 'vue'
import type { FieldLayout } from './MessageField.types'

defineOptions({ inheritAttrs: false })

/* --------------------------------- Props ---------------------------------- */
defineProps<{ startInset: string; isOpen: boolean; layout: FieldLayout }>()

defineExpose({ getBox: () => box.value })

/* --------------------------------- State ---------------------------------- */
const box = useTemplateRef<HTMLElement>('box')
</script>

<template>
  <div class="message-field__frame" :style="{ marginInlineStart: startInset }">
    <div class="message-field__surface" />
    <div
      ref="box"
      v-bind="$attrs"
      class="message-field__box"
      :class="{
        'message-field__box--wide': layout.isWide,
        'message-field__box--over-row': layout.isOverRow,
        'message-field__box--two-buttons': layout.hasTwoButtons,
        'message-field__box--led': layout.isLed,
        'message-field__box--cleared': layout.isCleared,
      }"
      :inert="!isOpen || undefined"
    >
      <slot />
    </div>
  </div>
</template>

<style scoped>
/*
 * The surface of a closing field is one card at every moment: its lower edge stays, its upper edge goes down and its
 * left one to the button, until it is the ground of the button. It has no content, so its size costs no layout of
 * the text. The content goes down with it, is cut inside its border and is gone halfway.
 */
.message-field__frame {
  position: absolute;
  inset-inline: 0;
  inset-block-end: 0;
  transition: margin-inline-start var(--numen-motion-float) var(--numen-easing);
}

.message-field__surface {
  --distance: calc(var(--closing) * (100% - var(--numen-float-size)));
  position: absolute;
  inset: var(--distance) 0 0 var(--distance);
  box-sizing: border-box;
  border: 1px solid var(--numen-rule);
  border-radius: 1.75rem;
  background: color-mix(
    in srgb,
    var(--numen-panel-bg) calc(100% * max(0, 5 * var(--closing) - 4)),
    var(--numen-raised)
  );
  box-shadow: var(--numen-panel-shadow);
  -webkit-backdrop-filter: blur(var(--numen-panel-blur)) saturate(180%);
  backdrop-filter: blur(var(--numen-panel-blur)) saturate(180%);
  transition:
    --closing var(--numen-motion-float) var(--numen-easing),
    backdrop-filter 0s var(--numen-motion-float);
}

/* An opaque surface shows no blur, so none is drawn while its size changes. */
.message-field--open .message-field__surface {
  -webkit-backdrop-filter: none;
  backdrop-filter: none;
  transition: --closing var(--numen-motion-float) var(--numen-easing);
}

.message-field__box {
  --distance: calc(var(--closing) * (100% - var(--numen-float-size)));
  position: relative;
  touch-action: none;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: end;
  box-sizing: border-box;
  min-block-size: var(--numen-float-size);
  padding: 0.9375rem 3.625rem 0.9375rem 1.25rem;
  border: 1px solid transparent;
  border-radius: 1.75rem;
  --shown: max(0, 1 - 2 * var(--closing));
  opacity: calc(var(--shown) * var(--shown));
  transform: translateY(var(--distance));
  clip-path: inset(
    0.0625rem 0.0625rem calc(var(--distance) + 0.0625rem) calc(var(--distance) + 0.0625rem) round
      1.6875rem
  );
  transition: --closing var(--numen-motion-float) var(--numen-easing);
}

/* An open field takes the height of its text. */
.message-field--open .message-field__frame {
  position: relative;
}

.message-field--open .message-field__box {
  pointer-events: auto;
}

/* The cleared box stands higher than the box of one line under it. */
.message-field--open .message-field__box--cleared {
  clip-path: none;
}

/* The buttons stand in a row of their own under a text of several lines. */
.message-field .message-field__box--wide {
  padding: 1.375rem 1.25rem var(--numen-field-row);
}

/* The text itself holds the room of the row. */
.message-field .message-field__box--over-row {
  padding-block-end: 0;
}

.message-field--pinned .message-field__box--wide {
  padding-block-start: 0.9375rem;
}

.message-field .message-field__box--led:not(.message-field__box--wide) {
  padding-inline-start: 3.25rem;
}

.message-field .message-field__box--two-buttons:not(.message-field__box--wide) {
  padding-inline-end: 6.375rem;
}

.message-field--dragged .message-field__surface,
.message-field--dragged .message-field__box {
  transition: none;
}

@media (prefers-reduced-motion: reduce) {
  .message-field__frame,
  .message-field .message-field__surface,
  .message-field__box {
    transition: none;
  }
}
</style>
