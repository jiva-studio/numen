<script setup lang="ts">
/**
 * The vaults: every vault of this phone with how it syncs, and the synced vaults of the identity in the cloud that are not
 * on the phone. A tap on a vault of the phone opens what can be done with it; a tap on a vault in the cloud gets it onto
 * the phone after its sheet asks. A vault of the phone whose sync is not known yet has a spinner in place of it.
 */
import { shallowRef } from 'vue'
import { ActionSheet, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { RemoteVault } from '@/entities/synced-vault'
import { VaultActions } from '@/features/vault-switch'
import { t } from '@/shared/lib/t'
import type { PhoneVaultRow, PhoneVaults } from '../../model/usePhoneVaults'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ vaults: PhoneVaults }>()

/* --------------------------------- State ---------------------------------- */
const cloudAsked = shallowRef<RemoteVault | null>(null)

/* -------------------------------- Handlers -------------------------------- */
function onPhoneOpen({ id, name }: PhoneVaultRow): void {
  runInBackground(props.vaults.menu.open({ id, name }), reportFailure)
}

function onAct(action: 'rename' | 'sync' | 'remove'): void {
  runInBackground(props.vaults.applyAction(action), reportFailure)
}

function onCloudDone(vault: RemoteVault): void {
  cloudAsked.value = null
  runInBackground(props.vaults.getFromCloud(vault), reportFailure)
}
</script>

<template>
  <SettingsGroup v-if="vaults.phone.value.length > 0" :title="t('settings.sync.onThisPhone')">
    <ValueRow
      v-for="vault in vaults.phone.value"
      :key="vault.id"
      :title="vault.name"
      :value="vault.value"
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
      data-testid="remote-vault"
      :data-vault-name="vault.name"
      @open="cloudAsked = vault"
    />
  </SettingsGroup>

  <VaultActions :actions="vaults.menu" @act="onAct" />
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
</template>
