<script setup lang="ts">
import RecordingTab from './RecordingTab.vue'
import type { Recordings } from '../types'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ readonly state: { readonly path: string }; readonly recordings: Recordings }>()
</script>

<template>
  <RecordingTab :key="state.path" :state="state" :recordings="recordings" />
</template>
