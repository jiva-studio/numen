<script setup lang="ts">
/** The tags of a note drawn under its box in the plex. */
import { computed } from 'vue'
import { getTagColor, getTags } from '../lib/tags'
import type { PlexNode } from '../lib/plex'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ node: PlexNode }>()

/* --------------------------------- State ---------------------------------- */
/** The tags drawn under a note: at most two chips, side by side when the width of the note holds them, else one above the other. */
const CHIP_HEIGHT = 15
const CHIP_GAP = 4
const CHIP_PAD = 7
const DOT = 8
const LETTER = 5.6
const chips = computed(() => getChips(props.node))

/* -------------------------------- Helpers --------------------------------- */
interface Chip {
  readonly tag: string
  readonly x: number
  readonly row: number
  readonly width: number
}
function getChips(node: PlexNode): Chip[] {
  const sizes = getTags(node.path)
    .slice(0, 2)
    .map((tag) => ({ tag, width: CHIP_PAD * 2 + DOT + 4 + tag.length * LETTER }))
  const total = sizes.reduce((sum, one) => sum + one.width, 0) + CHIP_GAP * (sizes.length - 1)
  if (total > node.width + 8) {
    return sizes.map((one, row) => ({ ...one, row, x: node.x - one.width / 2 }))
  }
  let x = node.x - total / 2
  return sizes.map((one) => {
    const chip = { ...one, row: 0, x }
    x += one.width + CHIP_GAP
    return chip
  })
}
function getChipY(node: PlexNode, chip: Chip): number {
  return node.y + node.height / 2 + 3 + chip.row * (CHIP_HEIGHT + CHIP_GAP)
}
</script>

<template>
  <g>
    <g
      v-for="chip in chips"
      :key="chip.tag"
      class="plex__chip"
      :style="{ '--tag': getTagColor(chip.tag) }"
    >
      <rect
        class="plex__chip-box"
        :x="chip.x"
        :y="getChipY(node, chip)"
        :width="chip.width"
        :height="CHIP_HEIGHT"
        rx="7.5"
      />
      <circle
        class="plex__chip-dot"
        :cx="chip.x + 11"
        :cy="getChipY(node, chip) + CHIP_HEIGHT / 2"
        r="3.5"
      />
      <text
        class="plex__chip-text"
        :x="chip.x + 19"
        :y="getChipY(node, chip) + CHIP_HEIGHT / 2"
        dominant-baseline="central"
      >
        {{ chip.tag }}
      </text>
    </g>
  </g>
</template>

<style scoped>
.plex__chip-box {
  fill: color-mix(in srgb, var(--tag) 18%, transparent);
}

.plex__chip-dot {
  fill: var(--tag);
}

.plex__chip-text {
  fill: var(--numen-ink);
  font-size: var(--numen-text-1);
}
</style>
