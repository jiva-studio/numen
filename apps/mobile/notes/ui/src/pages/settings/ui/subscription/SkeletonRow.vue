<script setup lang="ts">
/** A settings row whose texts are not known yet: a skeleton of the given width in place of each. */
import { Skeleton } from '@numen/ui'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ nameWidth: string; valueWidth?: string }>(), { valueWidth: '' })
</script>

<template>
  <div class="settings-row-numen">
    <span class="skeleton-row__name">
      <Skeleton :wide="nameWidth" high="0.75em" is-pill />
      {{ WORDS.emptyLine }}
    </span>
    <Skeleton v-if="valueWidth" :wide="valueWidth" high="0.75em" is-pill />
  </div>
</template>

<style scoped>
.skeleton-row__name {
  flex: 1;
}
</style>
