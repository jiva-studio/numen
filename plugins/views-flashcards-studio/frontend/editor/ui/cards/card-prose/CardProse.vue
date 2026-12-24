<script setup lang="ts">
/**
 * What a card is written with, read as it is meant to be read.
 *
 * A template is HTML and is drawn as the markup it is, measured first against what
 * a card may be drawn with. Typesetting is the typography plugin's.
 */
import { computed } from 'vue'
import { findLinkHref, renderCardHtml, vMarkup } from '../../../../api/render'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  text: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  /**
   * A link was pressed, with what it points at and the press itself. Nothing
   * here follows it: what a link means is the caller's.
   */
  (event: 'follow', href: string, press: MouseEvent): void
}>()

/* --------------------------------- State ---------------------------------- */
const html = computed(() => renderCardHtml(props.text))

/* -------------------------------- Handlers -------------------------------- */
const onClick = (press: MouseEvent) => {
  const href = findLinkHref(press)
  if (href) emit('follow', href, press)
}
</script>

<template>
  <div
    v-markup="html"
    class="card-content prose prose-sm prose-numen numen max-w-none break-words"
    @click="onClick"
  ></div>
</template>

<style scoped>
.prose {
  font-size: var(--local-prose-size);
  user-select: text;
  -webkit-user-select: text;

  /* A line written with no enclosing tag is not wrapped, so the breaks
     between such lines are kept and each reads as the line it is. */
  white-space: pre-wrap;
}
</style>

<style src="../../../../CardContent.css"></style>
