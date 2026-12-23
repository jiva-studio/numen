<script setup lang="ts">
/**
 * A settings row whose texts are not known yet: a skeleton of the given width in place of each. With `detailWidth` it
 * has the height of a row with a quieter line under its name.
 */
import { Skeleton } from '@numen/ui'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ nameWidth: string; detailWidth?: string; valueWidth?: string }>(), {
  detailWidth: '',
  valueWidth: '',
})
</script>

<template>
  <div class="settings-row-numen">
    <span class="skeleton-row__name">
      <Skeleton :wide="nameWidth" high="0.75em" is-pill />
      {{ WORDS.emptyLine }}
      <span v-if="detailWidth" class="skeleton-row__detail">
        <Skeleton :wide="detailWidth" high="0.75em" is-pill />
        {{ WORDS.emptyLine }}
      </span>
    </span>
    <Skeleton v-if="valueWidth" :wide="valueWidth" high="0.75em" is-pill />
  </div>
</template>

<style scoped>
.skeleton-row__name {
  flex: 1;
}

/* The metrics of the detail of ValueRow. */
.skeleton-row__detail {
  display: block;
  margin-block-start: 0.125rem;
  font-size: var(--numen-text-2);
}
</style>
