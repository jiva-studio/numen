<script setup lang="ts">
/**
 * A line of text on a settings page, outside the groups: what the page is for, or what to do on it. It is set as the
 * quieter lines of the rows are, and starts where the headings of the groups do, or where the title of the page does
 * with `align`. The intro of a page starts there too and stands closer to the title than a group does. In the alarm
 * tone it says what went wrong.
 */

/* --------------------------------- Props ---------------------------------- */
withDefaults(
  defineProps<{
    tone?: 'alarm' | undefined
    align?: 'group' | 'title'
    isIntro?: boolean
    isCentered?: boolean
  }>(),
  { tone: undefined, align: 'group', isIntro: false, isCentered: false },
)
</script>

<template>
  <p
    class="numen page-note"
    :class="{
      'page-note--alarm': tone === 'alarm',
      'page-note--title-aligned': isIntro || align === 'title',
      'page-note--intro': isIntro,
      'page-note--centered': isCentered,
    }"
  >
    <slot />
  </p>
</template>

<style scoped>
.page-note {
  margin: 0 var(--numen-sheet-row-pad) 1.5rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  line-height: var(--numen-line-height-relaxed);
}

.page-note--alarm {
  color: var(--numen-alarm);
}

.page-note--title-aligned {
  margin-inline: 0.25rem;
}

.page-note--intro {
  margin-block-start: -0.5rem;
}

.page-note--centered {
  text-align: center;
}
</style>
