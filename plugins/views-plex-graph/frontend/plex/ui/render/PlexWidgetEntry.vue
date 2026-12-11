<script setup lang="ts">
/** One view a plugin places at a node, drawn so that the views it draws are waited for until they have loaded. */
import { provideSlotLoading, type SlotLoading } from '@numen/plugin-sdk'
import type { PlexWidget } from '../../model/plexWidget'
import { getWidgetPluginId } from '../../lib/widgetPlugin'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  entry: PlexWidget
  loading: SlotLoading
  path: string
  isFilled: boolean
}>()

provideSlotLoading(props.loading, {
  key: props.entry.key,
  pluginId: getWidgetPluginId(props.entry),
})
</script>

<template>
  <div
    class="plex__widget"
    :class="{ 'plex__widget--filled': isFilled }"
    :data-plex-widget="entry.key"
  >
    <component :is="entry.component" :path="path" />
  </div>
</template>

<style scoped>
.plex__widget:empty {
  display: none;
}

.plex__widget--filled ~ .plex__widget--filled {
  margin-block-start: var(--widgets-gap);
}

.plex__widget {
  display: flex;
  justify-content: center;
  max-inline-size: 100%;
}
</style>
