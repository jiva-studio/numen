<script setup lang="ts">
/**
 * A group of settings rows on one card, under a small heading when it has one, and over a note that explains the rows
 * when it has one. A row of one line is as high as that line needs.
 */
import { GroupHeading } from '../group-heading'

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ title?: string; note?: string }>(), {
  title: '',
  note: '',
})
</script>

<template>
  <section class="numen settings-group">
    <GroupHeading v-if="title" class="settings-group__title" :title="title" />
    <div class="settings-group__rows">
      <slot />
    </div>
    <p v-if="note" class="settings-group__note">{{ note }}</p>
  </section>
</template>

<style scoped>
.settings-group {
  --settings-row-height: var(--numen-sheet-row-line);

  margin-block-end: 1.5rem;
}

.settings-group__title {
  margin: 0 var(--numen-sheet-row-pad) 0.5rem;
}

.settings-group__rows {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  padding: var(--numen-sheet-inset);
  border-radius: var(--numen-radius-sheet);
  background: var(--numen-raised);
}

.settings-group__note {
  margin: 0.5rem var(--numen-sheet-row-pad) 0;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  line-height: var(--numen-line-height-relaxed);
}
</style>
