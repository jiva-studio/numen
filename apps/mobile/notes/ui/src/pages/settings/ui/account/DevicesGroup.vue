<script setup lang="ts">
/**
 * The devices of the identity, each on one line with the first and the last group of its fingerprint, or with its
 * problem in place of it, and the link of a new one.
 * A device whose removal is under way turns a spinner instead, one whose removal is held says why under its name, and one that
 * cannot be opened is static.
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
      :detail="device.heldReason"
      is-detail-wrapped
      :value="device.problem || shortenFingerprint(device.fingerprint)"
      :is-mono="device.problem === ''"
      :is-busy="device.isRemoving"
      :busy-label="t('settings.devices.removing')"
      :is-static="!device.isThis && !device.isRemovable"
      data-testid="device"
      @open="emit('open', device)"
    />
    <ValueRow
      :title="t('deviceLink.linkNewDevice')"
      data-testid="link-device"
      @open="emit('link')"
    />
  </SettingsGroup>
</template>
