<script setup lang="ts">
/**
 * The line under a book's text: the way into its contents, the page in front,
 * and what is left of the chapter.
 */
import type { Pages } from '../lib/spread'
import { t } from '../../lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  front: Pages
  leftInChapter: number
  spreadCount: number
}>()
</script>

<template>
  <!-- Nothing on this line is pressed, so it lets a press through to the page
       behind. The count is carried over the book and what is left of the
       chapter is measured on the page in front. -->
  <footer class="book__foot text-small text-hushed">
    <span class="book__way"><slot name="way" /></span>
    <template v-if="spreadCount > 0">
      <span class="book__count">
        {{ t('book.position', { page: front.page, pages: front.pages }) }}
      </span>
      <span class="book__left">{{ t('book.left', { count: leftInChapter }) }}</span>
    </template>
  </footer>
</template>

<style scoped>
.book__foot {
  position: absolute;
  inset-block-end: var(--numen-inset-wide);
  inset-inline: var(--numen-inset-wide);
  display: grid;
  grid-template-columns: 1fr auto 1fr;
  align-items: baseline;
  pointer-events: none;
}

.book__count {
  grid-column: 2;
}

.book__left {
  grid-column: 3;
  justify-self: end;
}

/* The way into the contents carries nothing drawn around it. */
.book__way {
  grid-column: 1;
  justify-self: start;
  pointer-events: auto;
}
</style>
