<script setup lang="ts">
/** The "..." menu of a shared folder row; choosing an item emits its id. */
import { ref, useTemplateRef } from 'vue'
import { Ellipsis, LogOut, Unplug } from '@lucide/vue'
import { Menu, measureRect, type MenuItem, type Position } from '@numen/ui'

/* ----------------------------- Props & Emits ------------------------------ */
defineProps<{ label: string; items: readonly MenuItem[] }>()

const emit = defineEmits<{ (event: 'choose', id: string): void }>()

/* --------------------------------- State ---------------------------------- */
const trigger = useTemplateRef<HTMLButtonElement>('trigger')
const anchor = ref<{ at: Position; width: number } | null>(null)

/* -------------------------------- Handlers -------------------------------- */
function onClose(): void {
  anchor.value = null
}

function onToggle(): void {
  if (anchor.value !== null) {
    onClose()
    return
  }
  const box = measureRect(trigger.value)
  if (box !== undefined) anchor.value = { at: { x: box.left, y: box.bottom }, width: box.width }
}

function onChoose(id: string): void {
  onClose()
  emit('choose', id)
}
</script>

<template>
  <button
    ref="trigger"
    type="button"
    class="header-action"
    :aria-label="label"
    aria-haspopup="menu"
    :aria-expanded="anchor !== null"
    @click="onToggle"
  >
    <Ellipsis :size="14" aria-hidden="true" />
  </button>
  <Menu
    v-if="anchor"
    :items="items"
    :at="anchor.at"
    :asking="anchor.width"
    :from="trigger"
    :name="label"
    is-open
    trigger="keyboard"
    @choose="onChoose"
    @dismiss="onClose"
  >
    <template #icon="{ id }">
      <Unplug v-if="id === 'stop'" :size="14" aria-hidden="true" />
      <LogOut v-else-if="id === 'leave'" :size="14" aria-hidden="true" />
    </template>
  </Menu>
</template>
