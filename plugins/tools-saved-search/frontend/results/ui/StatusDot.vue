<script setup lang="ts">
/**
 * The dot after the title of the tab: the state of the run in its colour, named for a screen reader,
 * and a card of the run in a tooltip on hover and on focus: the state as its title, the facts of the
 * run as label and value rows with the times as they read from now, and the error and the warnings
 * under a rule.
 */
import { ref } from 'vue'
import { Tooltip, useTooltip } from '@numen/ui'
import type { StatusView } from '../lib/view'
import StatusTooltipBody from './StatusTooltipBody.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  status: StatusView
  getNow: () => number
}>()

/* --------------------------------- State ---------------------------------- */
const tip = useTooltip()
const openedAt = ref(0)

/* -------------------------------- Handlers -------------------------------- */
function onShow(event: Event) {
  openedAt.value = props.getNow()
  tip.open(event)
}

function onHide() {
  tip.close()
}
</script>

<template>
  <div class="saved-search__status">
    <span
      role="img"
      tabindex="0"
      class="saved-search__dot"
      :class="`saved-search__dot--${status.state}`"
      :aria-label="status.label"
      :aria-describedby="tip.describedBy.value"
      @mouseenter="onShow"
      @mouseleave="onHide"
      @focus="onShow"
      @blur="onHide"
      @keydown.escape="onHide"
    />
    <Tooltip v-if="tip.at.value" :id="tip.id" :at="tip.at.value" class="saved-search__tooltip">
      <StatusTooltipBody :status="status" :opened-at="openedAt" />
    </Tooltip>
  </div>
</template>
