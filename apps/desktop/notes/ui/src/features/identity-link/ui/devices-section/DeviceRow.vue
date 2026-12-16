<script setup lang="ts">
/**
 * One device of the identity: its name, when it was linked, its fingerprint and whether it is this
 * one. A right-click (or the Menu key) on another device opens a menu with Remove; this one has none.
 */
import { computed, useTemplateRef } from 'vue'
import { Trash2 } from '@lucide/vue'
import { NavigationRow } from '@numen/plugin-manager'
import { Fingerprint, Menu, useContextMenu, type MenuItem } from '@numen/ui'
import type { DeviceInfo } from '@/entities/identity'
import { formatLongDate } from '@/shared/lib/dates'
import { WORDS as words } from '../../words'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{ device: DeviceInfo }>()

const emit = defineEmits<{ (e: 'revoke', device: DeviceInfo): void }>()

/* --------------------------------- State ---------------------------------- */
const date = computed(() => formatLongDate(props.device.addedAt, 'en'))

const hasMenu = computed(() => !props.device.isThis && !props.device.isRevoked)
const row = useTemplateRef<HTMLElement>('row')
const { anchor, open, close: onClose } = useContextMenu()

const items: readonly MenuItem[] = [{ id: 'revoke', text: words.deviceRevoke }]

/* -------------------------------- Handlers -------------------------------- */
function onContextMenu(event: MouseEvent): void {
  if (hasMenu.value) open(event)
}

function onChoose(): void {
  onClose()
  emit('revoke', props.device)
}
</script>

<template>
  <li
    ref="row"
    class="device-row"
    :tabindex="hasMenu ? 0 : undefined"
    :aria-haspopup="hasMenu ? 'menu' : undefined"
    @contextmenu="onContextMenu"
  >
    <NavigationRow is-static :name="device.name" :detail="words.deviceLinked(date)">
      <template #name-suffix>
        <span v-if="device.isThis" class="settings-badge">{{ words.deviceThis }}</span>
      </template>
      <template #trail>
        <Fingerprint class="device-row__fingerprint" :value="device.fingerprint" is-short />
      </template>
    </NavigationRow>
    <Menu
      v-if="anchor"
      :items="items"
      :at="anchor"
      :from="row"
      :name="words.deviceMenu(device.name)"
      is-open
      @choose="onChoose"
      @dismiss="onClose"
    >
      <template #icon>
        <Trash2 :size="14" aria-hidden="true" />
      </template>
    </Menu>
  </li>
</template>

<style scoped>
.device-row__fingerprint {
  flex: none;
  color: var(--numen-hushed);
}
</style>
