<script setup lang="ts">
/**
 * A key cap: the keys held drawn as icons, and the letter held with them set in
 * type.
 *
 * A cap is one height whatever it holds, and every clearance in it is in `em`
 * against the type it is set in, so it is one shape at every size the interface
 * is drawn at.
 */
import { computed } from 'vue'
import { ICONS } from './icons'
import type { Keystroke } from './keys'

const props = defineProps<{ keys: Keystroke }>()

/**
 * The keystroke as words, in the order the keys are pressed. This is all that
 * screen reader users receive, and everything drawn is hidden from them.
 */
const labelText = computed(() =>
  [...props.keys.icons.map((icon) => ICONS[icon].label), props.keys.letter]
    .filter((word) => word !== '')
    .join(' '),
)

const getIconStyle = (icon: keyof typeof ICONS) => ({ '--fills': ICONS[icon].fills })
</script>

<template>
  <kbd class="cap">
    <span class="sr-only">{{ labelText }}</span>
    <component
      :is="ICONS[icon].icon"
      v-for="icon in keys.icons"
      :key="icon"
      class="cap__icon"
      :style="getIconStyle(icon)"
      :stroke-width="ICONS[icon].stroke"
      aria-hidden="true"
      focusable="false"
    />
    <span v-if="keys.letter" aria-hidden="true">{{ keys.letter }}</span>
  </kbd>
</template>

<style scoped>
/* Small text on the cap's background, inside a line at a quarter of the text color. */
/* The type is a token, so a cap in a footer and a cap on a row are identical. */
.cap {
  /* The corner of a key cap, which is tighter than the corner of a node. */
  --cap-radius: 0.25rem;
  /* How wide an icon filling the cap is drawn: the height of the letter beside
     it. */
  --cap-icon: 0.85em;
  /* The clearance between the parts of a cap, its height and least width, and the
     air at its sides. */
  --cap-gap: 0.1em;
  --cap-size: 1.6em;
  --cap-pad: 0.45em;

  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--cap-gap);
  block-size: var(--cap-size);
  min-inline-size: var(--cap-size);
  padding-inline: var(--cap-pad);
  border: var(--numen-stroke) solid color-mix(in oklab, var(--numen-raised), var(--numen-ink) 25%);
  border-radius: var(--cap-radius);
  background: var(--numen-raised);
  color: var(--numen-ink);
  font-family: var(--numen-font-sans);
  font-size: var(--numen-text-1);
  line-height: var(--numen-line-height-none);
}

/* Lucide draws every icon centred on its own grid, so one box and one middle
   put every icon and the letter on one line. An icon drawn larger than the box
   is drawn over the air its own grid leaves at the sides, and the clearance
   between icons stays the box's. */
.cap__icon {
  flex: none;
  inline-size: var(--cap-icon);
  block-size: var(--cap-icon);
  transform: scale(var(--fills));
}
</style>
