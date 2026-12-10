<script setup lang="ts">
/** The tags of a file as overlapping dots at the end of its row in the tree. */
import { getTagColor } from '../lib/tags'

defineProps<{ tags: readonly string[] }>()
</script>

<template>
  <span v-if="tags.length > 0" class="tag-dots" role="img" :aria-label="tags.join(', ')">
    <span
      v-for="tag in tags.slice(0, 2)"
      :key="tag"
      class="tag-dots__dot"
      :style="{ '--tag': getTagColor(tag) }"
    />
    <span v-if="tags.length > 2" class="tag-dots__rest">+{{ tags.length - 2 }}</span>
  </span>
</template>

<style scoped>
.tag-dots {
  --ring: 0.125rem;
  --dot: 0.625rem;

  display: inline-flex;
  align-items: center;
  font-size: var(--numen-text-1);
  line-height: var(--numen-line-height-none);
}

.tag-dots__dot {
  box-sizing: content-box;
  inline-size: var(--dot);
  block-size: var(--dot);
  border-radius: 50%;
  background: var(--tag);
  box-shadow: 0 0 0 var(--ring) var(--tree-row-bg);
}

.tag-dots__dot + .tag-dots__dot {
  margin-inline-start: calc(var(--dot) / -2);
}

.tag-dots__rest {
  margin-inline-start: calc(var(--ring) * 2);
}
</style>
