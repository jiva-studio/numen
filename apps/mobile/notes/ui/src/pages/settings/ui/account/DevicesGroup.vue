<script setup lang="ts">
/**
 * The devices of the identity, each with the first and the last group of its fingerprint, and the link of a new one.
 * A device whose removal is under way turns a spinner instead, and one that cannot be opened is static.
 */
import { SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import { shortenFingerprint } from '../../lib/fingerprint'
import type { DeviceRow } from '../../model/useDevices'

defineProps<{ devices: readonly DeviceRow[] }>()
const emit = defineEmits<{ open: [device: DeviceRow]; link: [] }>()
</script>

<template>
  <SettingsGroup :title="t('settings.devices.title')">
    <ValueRow
      v-for="device in devices"
      :key="device.fingerprint"
      :title="device.name"
      :detail="device.detail"
      :value="shortenFingerprint(device.fingerprint)"
      is-mono
      :is-busy="device.isRemoving"
      :busy-label="t('settings.devices.removing')"
      :is-static="!device.isThis && !device.isRemovable"
      data-testid="device"
      @open="emit('open', device)"
    />
    <ValueRow
      :title="t('deviceLink.linkNewDevice')"
      :detail="t('deviceLink.hostStep')"
      data-testid="link-device"
      @open="emit('link')"
    />
  </SettingsGroup>
</template>
