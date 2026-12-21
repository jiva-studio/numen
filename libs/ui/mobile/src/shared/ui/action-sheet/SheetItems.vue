<script setup lang="ts">
/** The items of an action sheet, one under another, each with the lead the caller draws for it. */
import type { SheetAction, SheetLead } from './ActionSheet.types'
import SheetItem from './SheetItem.vue'

/* --------------------------------- Props ---------------------------------- */
withDefaults(
  defineProps<{
    items: readonly SheetAction[]
    current: string | null
    currentLabel: string
    awayLabel: string
    lead?: SheetLead | undefined
  }>(),
  { lead: undefined },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ act: [id: string] }>()
</script>

<template>
  <SheetItem
    v-for="item in items"
    :key="item.id"
    :item="item"
    :is-option="current !== null"
    :is-current="item.id === current"
    :current-label="currentLabel"
    :away-label="awayLabel"
    :lead="lead"
    @act="emit('act', item.id)"
  />
</template>
