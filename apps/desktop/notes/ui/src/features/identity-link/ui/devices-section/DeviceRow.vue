<script setup lang="ts">
/**
 * One device of the identity: its name, when it was linked, its fingerprint and whether it is this
 * one. A right-click (or the Menu key) on another device opens a menu with Remove; this one has none, and
 * neither has a device whose removal waits for the account server. A removal under way turns a spinner in the
 * place of the fingerprint. Under the row stands where else a removal is.
 */
import { computed, useTemplateRef } from 'vue'
import { Trash2 } from '@lucide/vue'
import { NavigationRow } from '@numen/plugin-manager'
import { Menu, formatDay, getDateLocale, getNow, useContextMenu, type MenuItem } from '@numen/ui'
import { AccountNeeded, type AccountPlugin, type DeviceInfo } from '@/entities/identity'
import { t } from '@/shared/lib/t'
import { getRemovalText, isRemoving } from '../../lib/removal'
import DeviceTrail from './DeviceTrail.vue'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{ device: DeviceInfo; account?: AccountPlugin }>()

const emit = defineEmits<{ (e: 'revoke', device: DeviceInfo): void }>()

/* --------------------------------- State ---------------------------------- */
const linked = computed(() => {
  const date = formatDay(props.device.addedAt, getNow(), getDateLocale())
  return date === '' ? t('devices.linked') : t('devices.linkedOn', { date })
})

const hasMenu = computed(
  () => !props.device.isThis && !props.device.isRevoked && !isRemoving(props.device),
)
const isPending = computed(() => props.device.removal === 'pending')
const status = computed(() => getRemovalText(props.device))
/* A removal that waits on the account server waits on Numen Account, which may be off. */
const isAccountNeeded = computed(
  () => props.account?.isEnabled.value === false && isRemoving(props.device),
)
const row = useTemplateRef<HTMLElement>('row')
const { anchor, open, close: onClose } = useContextMenu()

const items = computed<readonly MenuItem[]>(() => [{ id: 'revoke', text: t('devices.remove') }])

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
    <NavigationRow is-static :name="device.name" :detail="linked" :aria-busy="isPending">
      <template #name-suffix>
        <span v-if="device.isThis" class="settings-badge">{{ t('devices.thisDevice') }}</span>
      </template>
      <template #trail>
        <DeviceTrail :fingerprint="device.fingerprint" :is-pending="isPending" />
      </template>
    </NavigationRow>
    <AccountNeeded
      v-if="isAccountNeeded && account"
      :text="t('devices.removalNeedsAccount')"
      :account="account"
    />
    <p v-else-if="status !== ''" class="device-row__status" role="status">
      {{ status }}
    </p>
    <Menu
      v-if="anchor"
      :items="items"
      :at="anchor"
      :from="row"
      :name="t('devices.actions', { name: device.name })"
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
.device-row__status {
  margin: 0;
  padding: 0 0.75rem 0.5rem;
  font-size: var(--numen-text-2);
  color: var(--numen-hushed);
}
</style>
