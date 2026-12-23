<script setup lang="ts">
/**
 * A card of the subscription before the first answer: the rows of the current plan (`plan`) or of its management
 * (`actions`) in their final size, with a skeleton in place of each text. It is hidden from a screen reader.
 */
import { SettingsGroup } from '@numen/mobile-ui'
import { WORDS } from '../../words'
import SkeletonRow from './SkeletonRow.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ card: 'plan' | 'actions' }>()
</script>

<template>
  <SettingsGroup v-if="card === 'plan'" :title="WORDS.emptyLine" aria-hidden="true">
    <SkeletonRow name-width="2.5rem" value-width="5.5rem" />
    <SkeletonRow name-width="4rem" value-width="7rem" />
    <SkeletonRow name-width="4.5rem" value-width="6rem" />
  </SettingsGroup>
  <SettingsGroup v-else aria-hidden="true">
    <SkeletonRow name-width="9.5rem" />
    <SkeletonRow name-width="10.5rem" />
  </SettingsGroup>
</template>
