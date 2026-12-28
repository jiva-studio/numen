<script setup lang="ts">
/**
 * The devices of the identity: a list with the fingerprint of each (this device alone until the list arrives), the
 * dialog that links a new device by a QR code when `isLinking` is set, and the revoke of a device after a question.
 * A right-click on a device that is not this one opens a menu with Remove; a hint says so. Above the list stands a note
 * of each device that joined the identity since the list was last on the screen.
 */
import { computed } from 'vue'
import { ConfirmDialog } from '@numen/ui'
import type { AccountPlugin, DeviceInfo } from '@/entities/identity'
import type { DeviceCalls } from '../../model/types'
import { useDevices } from '../../model/useDevices'
import { useHostLink } from '../../model/useHostLink'
import { t } from '@/shared/lib/t'
import { LinkDialog } from '../link-dialog'
import DeviceRow from './DeviceRow.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  calls: DeviceCalls
  current?: DeviceInfo
  isLinking: boolean
  account?: AccountPlugin
}>()

const emit = defineEmits<{ (e: 'update:is-linking', value: boolean): void }>()

/* --------------------------------- State ---------------------------------- */
const { asked, problem, joined, refresh, confirmRevoke } = useDevices(() => props.calls)
const host = useHostLink(
  () => props.calls.link,
  () => props.isLinking,
  () => props.calls.writeMessage,
)
const shown = computed(() => {
  const listed = props.calls.list.value
  if (listed.length > 0 || props.current === undefined) return listed
  return [props.current]
})

/* -------------------------------- Handlers -------------------------------- */
function onClose(): void {
  emit('update:is-linking', false)
  refresh()
}
</script>

<template>
  <section class="devices" :aria-label="t('devices.title')">
    <p v-for="text in joined" :key="text" role="status" class="devices__joined">{{ text }}</p>
    <ul class="devices__list" :aria-label="t('devices.title')">
      <DeviceRow
        v-for="device in shown"
        :key="device.fingerprint"
        :device="device"
        v-bind="account === undefined ? {} : { account }"
        @revoke="asked = $event"
      />
    </ul>
    <p v-if="problem !== ''" role="alert" class="devices__problem">{{ problem }}</p>

    <LinkDialog
      v-if="host"
      :state="host.state.value"
      @extra="host.copy"
      @submit="host.submit"
      @decline="host.decline"
      @close="onClose"
    />
    <ConfirmDialog
      v-if="asked !== undefined"
      tone="danger"
      :text="t('devices.removeWarning', { name: asked.name, fingerprint: asked.fingerprint })"
      :label="t('devices.removeTitle')"
      :close-label="t('common.close')"
      :confirm-text="t('devices.remove')"
      :cancel-text="t('common.cancel')"
      @confirm="confirmRevoke"
      @cancel="asked = undefined"
    />
  </section>
</template>

<style scoped>
.devices {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.devices__list {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
}

.devices__joined {
  margin: 0;
  padding: var(--settings-row-pad) var(--settings-card-pad) 0;
  font-size: var(--numen-text-2);
  color: var(--numen-hushed);
}

.devices__problem {
  margin: 0;
  padding: 0 1rem 0.75rem;
  font-size: var(--numen-text-2);
  color: var(--numen-alarm);
}
</style>
