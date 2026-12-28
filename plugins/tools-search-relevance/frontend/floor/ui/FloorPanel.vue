<script setup lang="ts">
/**
 * The search relevance section of the plugin's settings: the threshold below which a match is
 * not shown, how it was chosen, and the noise measured on the vault.
 */
import { onMounted } from 'vue'
import { Button } from '@numen/ui'
import type { JsonValue } from '@numen/plugin-sdk'
import { useFloor } from '../model/useFloor'
import type { FloorClient } from '../model/types'
import FloorDetails from './FloorDetails.vue'
import { t } from '../../lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  pluginId: string
  values: Readonly<Record<string, JsonValue>>
  client?: FloorClient
}>()

/* --------------------------------- State ---------------------------------- */
const floor = useFloor(props.client === undefined ? {} : { client: props.client })
const { state } = floor.threshold
const { status, loadError } = floor.progress
const { load, reportFailure } = floor.actions

/* --------------------------------- Hooks ---------------------------------- */
onMounted(() => {
  load().catch(reportFailure)
})

/* -------------------------------- Handlers -------------------------------- */
function onRetry(): void {
  load().catch(reportFailure)
}
</script>

<template>
  <section class="flex flex-col gap-3" :aria-label="t('panel.title')" data-testid="floor-panel">
    <p
      v-if="status === 'loading'"
      class="text-small text-hushed"
      role="status"
      data-testid="floor-loading"
    >
      {{ t('panel.loading') }}
    </p>

    <div v-else-if="status === 'error'" class="flex flex-col gap-2" data-testid="floor-load-error">
      <p class="text-small text-alarm" role="alert">{{ t('panel.loadFailed') }} {{ loadError }}</p>
      <div>
        <Button variant="outline" @click="onRetry">{{ t('panel.retry') }}</Button>
      </div>
    </div>

    <FloorDetails v-else-if="state !== null" :floor="floor" :state="state" />
  </section>
</template>
