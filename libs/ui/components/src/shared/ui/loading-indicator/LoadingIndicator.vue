<script setup lang="ts">
/** A spinner and its label, drawn while a pane is loading its content. */
import { useDelayedFlag } from '@/shared/model/useDelayedFlag'
import { Spinner } from '../spinner'

const props = withDefaults(defineProps<{ label: string; delay?: number }>(), {
  delay: 400,
})

// What arrives within the delay replaces an empty pane, so no ring flashes before it.
const isShown = useDelayedFlag(() => props.delay)
</script>

<template>
  <div
    class="loading-indicator numen text-hushed flex h-full w-full items-center justify-center gap-2 font-sans"
    role="status"
    aria-busy="true"
    :data-shown="isShown"
  >
    <template v-if="isShown">
      <Spinner class="loading-indicator__ring" />
      <span>{{ props.label }}</span>
    </template>
  </div>
</template>

<style scoped>
/* The surface the pane is on sets these: a ring in the line of the words, or one over them. */
.loading-indicator {
  flex-direction: var(--numen-loading-direction);
  font-size: var(--numen-loading-text);
  line-height: var(--numen-loading-line);
}

.loading-indicator__ring {
  --spinner-size: var(--numen-loading-ring);
  --spinner-thickness: var(--numen-loading-ring-line);
}
</style>
