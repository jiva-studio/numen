<script setup lang="ts">
/**
 * The pane of an open tab, drawn by the kind of the tab with the state of the tab; an empty block where the
 * tab is not open. A tab opened again under its id draws a new pane.
 */
import type { Component } from 'vue'
import { createTabStateKeys } from '@/entities/tab'

defineProps<{
  tab: { readonly kind: { readonly pane: Component }; readonly state: object } | null
}>()

const getTabStateKey = createTabStateKeys()
</script>

<template>
  <component :is="tab.kind.pane" v-if="tab" :key="getTabStateKey(tab.state)" :state="tab.state" />
  <div v-else />
</template>
