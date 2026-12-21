<script setup lang="ts">
/**
 * One device of the identity: its name, when it was linked or, for a removed one, by which device and when it was
 * removed, its fingerprint and whether it is this one. A right-click (or the Menu key) on another device opens a menu
 * with Remove; this one has none, and neither has a removed device or one whose removal waits for the account server.
 * Under the row stands where a removal is, or why it failed.
 */
import { computed, useTemplateRef } from 'vue'
import { Trash2 } from '@lucide/vue'
import { NavigationRow } from '@numen/plugin-manager'
import { Fingerprint, Menu, useContextMenu, type MenuItem } from '@numen/ui'
import { AccountNeeded, type AccountPlugin, type DeviceInfo } from '@/entities/identity'
import { formatLongDate } from '@/shared/lib/dates'
import { WORDS as words } from '../../words'
import { getRemovalText, isRemoving } from '../../lib/removal'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{ device: DeviceInfo; account?: AccountPlugin }>()

const emit = defineEmits<{ (e: 'revoke', device: DeviceInfo): void }>()

/* --------------------------------- State ---------------------------------- */
const detail = computed(() =>
  props.device.isRevoked
    ? words.deviceRemoved(props.device.removedBy, formatLongDate(props.device.removedAt, 'en'))
    : words.deviceLinked(formatLongDate(props.device.addedAt, 'en')),
)

const hasMenu = computed(
  () => !props.device.isThis && !props.device.isRevoked && !isRemoving(props.device),
)
const status = computed(() => getRemovalText(props.device))
/* A removal that waits on the account server waits on Numen Account, which may be off. */
const isAccountNeeded = computed(
  () => props.account?.isEnabled.value === false && isRemoving(props.device),
)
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
    <NavigationRow is-static :name="device.name" :detail="detail">
      <template #name-suffix>
        <span v-if="device.isThis" class="settings-badge">{{ words.deviceThis }}</span>
      </template>
      <template #trail>
        <Fingerprint class="device-row__fingerprint" :value="device.fingerprint" is-short />
      </template>
    </NavigationRow>
    <AccountNeeded
      v-if="isAccountNeeded && account"
      :text="words.deviceRemovalNeedsAccount"
      :account="account"
    />
    <p
      v-else-if="status !== ''"
      class="device-row__status"
      :role="device.removal === 'failed' ? 'alert' : 'status'"
    >
      {{ status }}
    </p>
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
.device-row__status {
  margin: 0;
  padding: 0 0.75rem 0.5rem;
  font-size: var(--numen-text-2);
  color: var(--numen-hushed);
}

.device-row__fingerprint {
  flex: none;
  color: var(--numen-hushed);
}
</style>
