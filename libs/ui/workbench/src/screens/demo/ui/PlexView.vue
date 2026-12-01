<script setup lang="ts">
/**
 * The note in focus with the notes around it: parents above, children below, jumps to the left and
 * siblings to the right, joined by lines that carry the words written on the link. The notes are fixed.
 */
import { PLEX_HEIGHT, PLEX_WIDTH, PLEX_LAYOUT, type PlexNode } from '../lib/plex'
import { getTagColor, getTags } from '../lib/tags'
import PlexArrow from './PlexArrow.vue'
import PlexEdgeView from './PlexEdgeView.vue'

/* -------------------------------- Helpers --------------------------------- */
const getLabelId = (index: number): string => `plex-edge-${index}`
const getBoxX = (node: PlexNode): number => node.x - node.width / 2
const getBoxY = (node: PlexNode): number => node.y - node.height / 2

/** The tags drawn under a note: at most two chips, side by side when the width of the note holds them, else one above the other. */
const CHIP_HEIGHT = 15
const CHIP_GAP = 4
const CHIP_PAD = 7
const DOT = 8
const LETTER = 5.6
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
const getChipY = (node: PlexNode, chip: Chip): number =>
  node.y + node.height / 2 + 3 + chip.row * (CHIP_HEIGHT + CHIP_GAP)
</script>

<template>
  <div class="plex">
    <svg
      class="plex__canvas"
      :viewBox="`0 0 ${PLEX_WIDTH} ${PLEX_HEIGHT}`"
      role="img"
      aria-label="Plex"
    >
      <PlexArrow />

      <PlexEdgeView
        v-for="(edge, index) in PLEX_LAYOUT.edges"
        :key="edge.id"
        :edge="edge"
        :label-id="getLabelId(index)"
      />

      <g
        v-for="node in PLEX_LAYOUT.nodes"
        :key="node.path"
        class="plex__node"
        :data-relation="node.relation"
      >
        <rect
          class="plex__box"
          :x="getBoxX(node)"
          :y="getBoxY(node)"
          :width="node.width"
          :height="node.height"
          rx="8"
        />
        <text
          class="plex__title"
          :x="node.x"
          :y="node.y"
          text-anchor="middle"
          dominant-baseline="central"
        >
          {{ node.text }}
        </text>
        <g
          v-for="chip in getChips(node)"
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
          <circle class="plex__chip-dot" :cx="chip.x + 11" :cy="getChipY(node, chip) + CHIP_HEIGHT / 2" r="3.5" />
          <text class="plex__chip-text" :x="chip.x + 19" :y="getChipY(node, chip) + CHIP_HEIGHT / 2" dominant-baseline="central">{{ chip.tag }}</text>
        </g>
      </g>
    </svg>
  </div>
</template>

<style scoped>
.plex {
  block-size: 100%;
  inline-size: 100%;
}

.plex__canvas {
  display: block;
  inline-size: 100%;
  block-size: 100%;
  font-family: var(--numen-font-sans);
  user-select: none;
  -webkit-user-select: none;
}

.plex__node {
  --hue: var(--numen-relation-child);
}

.plex__node[data-relation='parent'] {
  --hue: var(--numen-relation-parent);
}

.plex__node[data-relation='jump'] {
  --hue: var(--numen-relation-jump);
}

.plex__node[data-relation='reference'] {
  --hue: var(--numen-relation-reference);
}

.plex__node[data-relation='sibling'] {
  --hue: var(--numen-relation-sibling);
}

.plex__box {
  fill: var(--numen-raised);
  stroke: var(--hue);
  stroke-width: var(--numen-stroke);
  transition: fill var(--numen-motion-hover) var(--numen-easing);
}

.plex__title {
  fill: var(--numen-ink);
  font-size: var(--numen-font-size);
}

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

.plex__node[data-relation='focus'] .plex__box {
  fill: var(--numen-accent);
  stroke: var(--numen-accent);
}

.plex__node[data-relation='focus'] .plex__title {
  fill: var(--numen-accent-ink);
  font-size: calc(1.35 * var(--numen-font-size));
}
</style>
