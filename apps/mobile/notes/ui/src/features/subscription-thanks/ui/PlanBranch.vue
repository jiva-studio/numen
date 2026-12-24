<script setup lang="ts">
/** A note of the plex in its place, with the line that connects it to the middle, in the colour of its relation. */
import { getEdgePath, type PlanNote } from '../lib/planNotes'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ note: PlanNote }>()
</script>

<template>
  <li>
    <svg class="plan-branch__edge" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
      <path
        :class="`plan-branch__edge--${note.relation}`"
        :d="getEdgePath(note)"
        vector-effect="non-scaling-stroke"
      />
    </svg>
    <span
      class="plan-branch__note"
      :class="`plan-branch__note--${note.relation}`"
      :style="{ left: `${note.x}%`, top: `${note.y}%` }"
      >{{ note.text }}</span
    >
  </li>
</template>

<style scoped>
.plan-branch__edge {
  position: absolute;
  inset: 0;
  inline-size: 100%;
  block-size: 100%;
  fill: none;
  stroke-width: var(--numen-edge-width);
}

.plan-branch__note {
  position: absolute;
  padding: 0.5625rem 1rem;
  border: var(--numen-edge-width) solid;
  border-radius: var(--numen-radius-pill);
  background: var(--numen-raised);
  line-height: var(--numen-line-height-snug);
  white-space: nowrap;
  transform: translate(-50%, -50%);
}

.plan-branch__note--parent {
  border-color: var(--numen-relation-parent);
}

.plan-branch__note--child {
  border-color: var(--numen-relation-child);
}

.plan-branch__note--jump {
  border-color: var(--numen-relation-jump);
}

.plan-branch__note--sibling {
  border-color: var(--numen-relation-sibling);
}

.plan-branch__edge--parent {
  stroke: var(--numen-relation-parent);
}

.plan-branch__edge--child {
  stroke: var(--numen-relation-child);
}

.plan-branch__edge--jump {
  stroke: var(--numen-relation-jump);
}

.plan-branch__edge--sibling {
  stroke: var(--numen-relation-sibling);
}
</style>
