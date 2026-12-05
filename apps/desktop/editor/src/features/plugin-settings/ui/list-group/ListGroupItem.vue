<script setup lang="ts">
/** One item of a list card: its value, cut with an ellipsis and told in full by a tooltip, and the button that removes it. The card styles the row. */
import { Trash2 } from '@lucide/vue'
import { Tooltip, useTooltip } from '@numen/ui'
import RowAction from '@/shared/ui/setting-row/RowAction.vue'

/* ----------------------------- Props & Emits ------------------------------ */
defineProps<{
  item: string
  removeLabel: string
}>()

const emit = defineEmits<{
  remove: []
}>()

/* --------------------------------- State ---------------------------------- */
const tip = useTooltip()
</script>

<template>
  <li>
    <span class="settings__list-value" @mouseenter="tip.open($event, item)" @mouseleave="tip.close">
      {{ item }}
    </span>
    <RowAction :label="removeLabel" @click="emit('remove')">
      <Trash2 :size="14" aria-hidden="true" />
    </RowAction>
    <Teleport to="body">
      <Tooltip v-if="tip.at.value && tip.text.value" :id="tip.id" :at="tip.at.value">
        {{ tip.text.value }}
      </Tooltip>
    </Teleport>
  </li>
</template>

<style scoped>
.settings__list-value {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-inline-size: 0;
  color: var(--numen-ink);
  font-size: var(--numen-text-2);
}
</style>
