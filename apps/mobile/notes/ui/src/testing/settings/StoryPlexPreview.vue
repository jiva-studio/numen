<script setup lang="ts">
/** The preview of the plex as the app draws it, with the real sample of the Plex plugin and the settings the story holds. */
import { defineComponent, h, watch, type Component } from 'vue'
import { createPluginStyles, type AnyTabKind } from '@numen/plugin-host'
import { PlexPreview } from '@/pages/plex'

type ReadLook = (context: {
  settings: {
    get: (key: string) => unknown
    onChange: (key: string, handler: (value: unknown) => void) => void
  }
}) => object

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ setting: string; values: Readonly<Record<string, unknown>> }>()

/* --------------------------------- State ---------------------------------- */
const PLEX = 'md.numen.views.plex.graph'

const [PlexSample] = Object.values(
  import.meta.glob<Component>('../../../../../../../plugins/views-plex-graph/frontend/ui/PlexSample.vue', {
    eager: true,
    import: 'default',
  }),
) as [Component]
const [readLook] = Object.values(
  import.meta.glob<ReadLook>('../../../../../../../plugins/views-plex-graph/frontend/model/look.ts', {
    eager: true,
    import: 'readLook',
  }),
) as [ReadLook]

const readSetting = (key: string): unknown => props.values[`${PLEX}/${key}`]
const look = readLook({
  settings: { get: readSetting, onChange: (key, handler) => watch(() => readSetting(key), handler) },
})
const component = defineComponent(() => () => h(PlexSample, { look }))
const kinds: readonly AnyTabKind[] = [
  { kind: 'plex', pluginId: PLEX, pane: component, open: () => ({}), display: { placement: { pane: 'main', order: 0 } } },
]
const styles = createPluginStyles()
const settingsViews = new Map([['sample', { id: 'sample', component }]])
</script>

<template>
  <PlexPreview :kinds="kinds" :styles="styles" :get-settings-views="() => settingsViews" />
</template>
