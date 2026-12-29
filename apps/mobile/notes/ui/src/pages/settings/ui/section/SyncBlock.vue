<script setup lang="ts">
/**
 * The vaults of Numen Sync: every vault of this phone with how it syncs, and the synced vaults of the identity in the
 * cloud that are not on the phone. A tap on a vault of the phone that is not synced turns sync on for it; a tap on a
 * vault in the cloud gets it onto the phone; each asks first in a sheet. New vault, at the foot of the page, asks for a
 * name and makes a synced vault of it. A vault of the phone whose sync is not known yet has a spinner in place of it and opens no sheet. A synced vault of the phone is removed from it after
 * its sheet asks.
 */
import { ref, shallowRef } from 'vue'
import {
  ActionSheet,
  PageNote,
  SettingsGroup,
  SwitchRow,
  TextField,
  ValueRow,
} from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { RemoteVault, SyncedData } from '@/entities/synced-vault'
import { t } from '@/shared/lib/t'
import type { PhoneVaultRow, PhoneVaults } from '../../model/usePhoneVaults'
import type { SyncState } from '../../model/useSyncPage'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  sync: SyncState
  vaults: PhoneVaults
  hasNoIdentity: boolean
  data: SyncedData
}>()

/* --------------------------------- State ---------------------------------- */
const phoneAsked = shallowRef<PhoneVaultRow | null>(null)
const cloudAsked = shallowRef<RemoteVault | null>(null)
const newName = ref(t('vaults.newVaultName'))
const { isNaming } = props.vaults

/* -------------------------------- Handlers -------------------------------- */
function onPhoneOpen(vault: PhoneVaultRow): void {
  if (vault.isSynced === undefined) return
  phoneAsked.value = vault
}

function onPhoneDone(vault: PhoneVaultRow): void {
  phoneAsked.value = null
  const { act } = props.vaults
  runInBackground(
    vault.isSynced ? act.removeFromPhone(vault) : act.turnOnSync(vault.id),
    reportFailure,
  )
}

function onCloudDone(vault: RemoteVault): void {
  cloudAsked.value = null
  runInBackground(props.vaults.act.getFromCloud(vault), reportFailure)
}

function onNaming(isOpen: boolean): void {
  if (isOpen) newName.value = t('vaults.newVaultName')
  isNaming.value = isOpen
}

function onCreate(): void {
  const name = newName.value.trim()
  isNaming.value = false
  if (name) runInBackground(props.vaults.act.create(name), reportFailure)
}
</script>

<template>
  <PageNote v-if="hasNoIdentity && sync.stage.value === 'noIdentity'" is-intro>
    {{ t('settings.identity.noIdentity') }}
  </PageNote>
  <template v-else-if="sync.stage.value === 'identity'">
    <SettingsGroup :title="t('settings.sync.onThisPhone')">
      <ValueRow
        v-for="vault in vaults.phone.value"
        :key="vault.id"
        :title="vault.name"
        :value="vault.detail"
        :is-busy="vault.isSynced === undefined"
        :busy-label="t('vaults.loading')"
        data-testid="phone-vault"
        :data-vault-name="vault.name"
        @open="onPhoneOpen(vault)"
      />
    </SettingsGroup>
    <SettingsGroup v-if="vaults.cloud.value.length > 0" :title="t('settings.sync.inTheCloud')">
      <ValueRow
        v-for="vault in vaults.cloud.value"
        :key="vault.remoteId"
        :title="vault.name"
        :detail="t('vaults.notOnPhone')"
        data-testid="remote-vault"
        :data-vault-name="vault.name"
        @open="cloudAsked = vault"
      />
    </SettingsGroup>
    <SettingsGroup v-if="data.rows.value.length > 0" :title="t('settings.sync.syncedData')">
      <SwitchRow
        v-for="row in data.rows.value"
        :key="`${row.owner}/${row.id}`"
        :model-value="row.isOn"
        :title="row.title"
        @update:model-value="data.toggle(row, $event)"
      />
    </SettingsGroup>
    <PageNote v-if="data.problem.value" tone="alarm" role="alert">
      {{ data.problem.value }}
    </PageNote>
    <PageNote v-if="vaults.problem.value" tone="alarm" role="alert">
      {{ vaults.problem.value }}
    </PageNote>
  </template>

  <ActionSheet
    v-if="phoneAsked"
    open
    :title="phoneAsked.name"
    :detail="phoneAsked.detail"
    :items="[]"
    :cancel-label="t('common.cancel')"
    :done-label="phoneAsked.isSynced ? t('settings.sync.removeFromPhone') : t('vaults.turnOnSync')"
    :done-tone="phoneAsked.isSynced ? 'alarm' : undefined"
    @update:open="phoneAsked = null"
    @done="onPhoneDone(phoneAsked)"
  />
  <ActionSheet
    v-if="cloudAsked"
    open
    :title="cloudAsked.name"
    :detail="t('vaults.notOnPhone')"
    :items="[]"
    :cancel-label="t('common.cancel')"
    :done-label="t('vaults.turnOnSync')"
    @update:open="cloudAsked = null"
    @done="onCloudDone(cloudAsked)"
  />
  <ActionSheet
    :open="isNaming"
    :title="t('vaults.newVault')"
    :items="[]"
    :cancel-label="t('common.cancel')"
    :done-label="t('settings.create')"
    @update:open="onNaming"
    @done="onCreate"
  >
    <TextField
      v-model="newName"
      :label="t('settings.sync.vaultName')"
      is-selected-on-focus
      @enter="onCreate"
    />
  </ActionSheet>
</template>
