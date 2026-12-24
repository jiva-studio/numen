<script setup lang="ts">
/** The sample plex, drawn with the settings of the plugin: a tap moves the focus, and nothing is linked or opened. */
import { computed } from 'vue'
import { getInputStrategies, hasTouchPointer, useTypeSize } from '../plex'
import Plex from './Plex.vue'
import { getDrawnLook, getPlexOptions } from '../model/plexOptions'
import type { PlexLook } from '../model/plexLook'
import { useSamplePlex } from '../model/useSamplePlex'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ look: PlexLook }>()

/* --------------------------------- State ---------------------------------- */
const { graph, setFocus: onActivate } = useSamplePlex(props.look)
const type = useTypeSize()
const input = getInputStrategies(hasTouchPointer())
const options = computed(() => getPlexOptions(props.look, type.value))
const drawnLook = computed(() => getDrawnLook(props.look))
</script>

<template>
  <Plex
    :graph="graph"
    :options="options"
    :look="drawnLook"
    :behavior="input"
    :drag="{ creatable: [] }"
    @activate="onActivate"
  />
</template>
