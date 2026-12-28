<script setup lang="ts">
/**
 * The page of the identity, empty while it is not known whether the phone has one. With none: what Numen Sync needs,
 * and the three ways to get one, each a page (create it, restore it from the 12 words, or use the identity of another
 * device by its QR code). With one: its fingerprint in lines of four groups; that the recovery words were checked
 * once the backup is done (until then the words open from the problem of the screen that asks for the backup, or from
 * a row here while the screen does not show that problem, and the identity may be replaced by a restore from the 12
 * words, once a sheet asked); the devices of the identity, each with the first and the last group of its fingerprint
 * and this one marked, each opening a sheet with its whole fingerprint, in lines of four groups, and, for another
 * device, its removal; with the link of a new one; the deletion of the cloud data of the identity on the account
 * server, offered while the account server is chosen on this phone and the cloud data is not deleted, and the note
 * that it is deleted once it is; and the deletion of the identity from this phone. Removing a device and deleting the
 * cloud data or the identity ask first. Leaving the page says so.
 */
import { computed, onBeforeUnmount, shallowRef } from 'vue'
import { Fingerprint } from '@lucide/vue'
import { ActionSheet, CodeHeading, PageNote, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { PhoneIdentity } from '@/entities/identity'
import { t } from '@/shared/lib/t'
import { breakFingerprint } from '../../lib/fingerprint'
import type { CloudDataState } from '../../model/useCloudData'
import type { DeviceRow, Devices } from '../../model/useDevices'
import DevicesGroup from './DevicesGroup.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  identity: PhoneIdentity | undefined
  hasNoIdentity: boolean
  isBackupAsked: boolean
  isReplaceAsked: boolean
  devices: Devices
  cloudData: CloudDataState
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  create: []
  restore: []
  scan: []
  link: []
  replace: []
  keep: []
  words: []
  leave: []
}>()

/* --------------------------------- State ---------------------------------- */
const opened = shallowRef<DeviceRow | null>(null)
const isDeleting = shallowRef(false)
const isDeletingCloudData = shallowRef(false)
const code = computed(() => breakFingerprint(props.identity?.accountFingerprint ?? ''))

onBeforeUnmount(() => {
  emit('leave')
})

/* -------------------------------- Handlers -------------------------------- */
function onRemove(device: DeviceRow): void {
  opened.value = null
  runInBackground(props.devices.remove(device), reportFailure)
}

function onDelete(): void {
  runInBackground(props.devices.deleteIdentity(), reportFailure)
}

function onDeleteCloudData(): void {
  runInBackground(props.cloudData.remove(), reportFailure)
}
</script>

<template>
  <template v-if="hasNoIdentity">
    <PageNote is-intro>{{ t('settings.identity.noIdentity') }}</PageNote>
    <SettingsGroup>
      <ValueRow
        :title="t('settings.identity.create')"
        :detail="t('settings.identity.createDetail')"
        data-testid="create-identity"
        @open="emit('create')"
      />
      <ValueRow
        :title="t('settings.identity.restoreFromWords')"
        :detail="t('settings.identity.restoreFromWordsDetail')"
        data-testid="restore-from-words"
        @open="emit('restore')"
      />
      <ValueRow
        :title="t('deviceLink.useExisting')"
        :detail="t('deviceLink.joinHint')"
        data-testid="use-existing"
        @open="emit('scan')"
      />
    </SettingsGroup>
  </template>

  <template v-else-if="identity">
    <CodeHeading :icon="Fingerprint" :title="t('settings.identity.title')" :code="code" />
    <SettingsGroup v-if="identity.isBackedUp" :title="t('settings.identity.recoveryWords')">
      <ValueRow :title="t('settings.identity.wordsChecked')" :detail="t('settings.identity.noKeptWords')" is-static />
    </SettingsGroup>
    <template v-else>
      <SettingsGroup>
        <ValueRow
          v-if="!isBackupAsked"
          :title="t('settings.identity.recoveryWords')"
          data-testid="show-recovery-words"
          @open="emit('words')"
        />
        <ValueRow
          :title="t('settings.identity.restoreFromWords')"
          :detail="t('settings.identity.restoreFromWordsDetail')"
          data-testid="restore-from-words"
          @open="emit('restore')"
        />
      </SettingsGroup>
    </template>
    <DevicesGroup
      :devices="devices.rows.value"
      @open="opened = $event"
      @link="emit('link')"
    />
    <PageNote v-if="devices.problem.value" tone="alarm" role="alert">{{ devices.problem.value }}</PageNote>
    <PageNote v-if="cloudData.isDeleted.value" role="status">{{ t('settings.identity.cloudDataDeleted') }}</PageNote>
    <SettingsGroup>
      <ValueRow
        v-if="cloudData.canDelete.value"
        :title="t('settings.identity.deleteCloudData')"
        :detail="t('settings.identity.deleteCloudDataDetail')"
        data-testid="delete-cloud-data"
        @open="isDeletingCloudData = true"
      />
      <ValueRow :title="t('settings.identity.delete')" :detail="t('settings.identity.deleteDetail')" @open="isDeleting = true" />
    </SettingsGroup>
    <ActionSheet
      v-model:open="isDeletingCloudData"
      :title="t('settings.identity.deleteCloudData')"
      :detail="t('settings.identity.deleteCloudDataWarning', { role: cloudData.role.value })"
      :items="[]"
      :cancel-label="t('settings.cancel')"
      :done-label="t('settings.delete')"
      done-tone="alarm"
      @done="onDeleteCloudData"
    />
    <ActionSheet
      v-if="opened?.isThis"
      open
      :title="opened.name"
      :detail="opened.detail"
      :items="[]"
      :cancel-label="t('settings.done')"
      @update:open="opened = null"
    >
      <span class="account-page__fingerprint" data-testid="device-fingerprint">{{
        breakFingerprint(opened.fingerprint)
      }}</span>
    </ActionSheet>
    <ActionSheet
      v-else-if="opened"
      open
      :title="t('settings.devices.removeTitle')"
      :detail="t('settings.devices.removeWarning', { name: opened.name })"
      :items="[]"
      :cancel-label="t('settings.cancel')"
      :done-label="t('settings.devices.remove')"
      done-tone="alarm"
      @update:open="opened = null"
      @done="onRemove(opened)"
    >
      <span class="account-page__fingerprint" data-testid="device-fingerprint">{{
        breakFingerprint(opened.fingerprint)
      }}</span>
    </ActionSheet>
    <ActionSheet
      v-model:open="isDeleting"
      :title="t('settings.identity.deleteTitle')"
      :detail="t('settings.identity.deleteWarning')"
      :items="[]"
      :cancel-label="t('settings.cancel')"
      :done-label="t('settings.delete')"
      done-tone="alarm"
      @done="onDelete"
    />
    <ActionSheet
      :open="isReplaceAsked"
      :title="t('settings.identity.replaceTitle')"
      :detail="t('settings.identity.replaceText')"
      :items="[]"
      :cancel-label="t('settings.cancel')"
      :done-label="t('settings.identity.replace')"
      done-tone="alarm"
      @done="emit('replace')"
      @cancel="emit('keep')"
    />
  </template>
</template>

<style scoped>
.account-page__fingerprint {
  color: var(--numen-hushed);
  font-family: var(--numen-font-mono);
  font-size: 1.0625rem;
  letter-spacing: var(--numen-tracking-code);
  text-align: center;
  white-space: pre;
}
</style>
