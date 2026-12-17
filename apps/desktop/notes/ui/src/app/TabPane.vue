<script setup lang="ts">
/**
 * The pane of an open tab, drawn by the kind of the tab with the state of the tab; an empty block where the
 * tab is not open.
 */
import type { Component } from 'vue'

defineProps<{
  tab: { readonly kind: { readonly pane: Component }; readonly state: unknown } | null
}>()
</script>

<template>
  <component :is="tab.kind.pane" v-if="tab" :state="tab.state" />
  <div v-else />
</template>
