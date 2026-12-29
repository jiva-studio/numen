<script setup lang="ts">
/** The tab of a plugin as a full page over the views. */
import type { PluginPageProps } from './PluginPage.types'

/* --------------------------------- Props ---------------------------------- */
defineProps<PluginPageProps>()
</script>

<template>
  <div class="plugin-page">
    <component :is="page.pane" v-if="page" :state="page.state" />
  </div>
</template>

<style scoped>
.plugin-page {
  block-size: 100%;
}
</style>
