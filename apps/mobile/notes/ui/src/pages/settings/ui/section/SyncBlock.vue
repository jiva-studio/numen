<script setup lang="ts">
/**
 * The vaults of Numen Sync: every vault of this phone with how it syncs, and the synced vaults of the identity in the
 * cloud that are not on the phone. A tap on a vault of the phone that is not synced turns sync on for it; a tap on a
 * vault in the cloud gets it onto the phone; each asks first in a sheet. New vault, at the foot of the page, asks for a
 * name and makes a synced vault of it. A synced vault of the phone is removed from it after
 * its sheet asks; a refusal of the core opens the sheet again with the reason.
 */
import { ref, shallowRef } from 'vue'
import { ActionSheet, PageNote, SettingsGroup, TextField, ValueRow } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { RemoteVault } from '@/entities/synced-vault'
import type { PhoneVaultRow, PhoneVaults } from '../../model/usePhoneVaults'
import type { SyncState } from '../../model/useSyncPage'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ sync: SyncState; vaults: PhoneVaults }>()

/* --------------------------------- State ---------------------------------- */
const phoneAsked = shallowRef<PhoneVaultRow | null>(null)
const cloudAsked = shallowRef<RemoteVault | null>(null)
const newName = ref(WORDS.vaultName)
const { isNaming, removal } = props.vaults

/* -------------------------------- Handlers -------------------------------- */
function onPhoneOpen(vault: PhoneVaultRow): void {
  removal.value = ''
  phoneAsked.value = vault
}

function onPhoneDone(vault: PhoneVaultRow): void {
  phoneAsked.value = null
  runInBackground(vault.isSynced ? removeFromPhone(vault) : props.vaults.act.turnOnSync(vault.id), reportFailure)
}

function onCloudDone(vault: RemoteVault): void {
  cloudAsked.value = null
  runInBackground(props.vaults.act.getFromCloud(vault), reportFailure)
}

function onNaming(isOpen: boolean): void {
  if (isOpen) newName.value = WORDS.vaultName
  isNaming.value = isOpen
}

function onCreate(): void {
  const name = newName.value.trim()
  isNaming.value = false
  if (name) runInBackground(props.vaults.act.create(name), reportFailure)
}

/* -------------------------------- Helpers --------------------------------- */
async function removeFromPhone(vault: PhoneVaultRow): Promise<void> {
  await props.vaults.act.removeFromPhone(vault.id)
  if (props.vaults.removal.value) phoneAsked.value = vault
}
</script>

<template>
  <PageNote v-if="sync.stage.value === 'noIdentity'">{{ WORDS.noIdentity }}</PageNote>
  <template v-else-if="sync.stage.value === 'identity'">
    <SettingsGroup :title="WORDS.onThisPhone">
      <ValueRow
        v-for="vault in vaults.phone.value"
        :key="vault.id"
        :title="vault.name"
        :detail="vault.detail"
        data-testid="phone-vault"
        :data-vault-name="vault.name"
        @open="onPhoneOpen(vault)"
      />
    </SettingsGroup>
    <SettingsGroup v-if="vaults.cloud.value.length > 0" :title="WORDS.inTheCloud">
      <ValueRow
        v-for="vault in vaults.cloud.value"
        :key="vault.remoteId"
        :title="vault.name"
        :detail="WORDS.notOnPhone"
        data-testid="remote-vault"
        :data-vault-name="vault.name"
        @open="cloudAsked = vault"
      />
    </SettingsGroup>
    <PageNote v-if="vaults.problem.value" tone="alarm" role="alert">{{ vaults.problem.value }}</PageNote>
  </template>

  <ActionSheet
    v-if="phoneAsked"
    open
    :title="phoneAsked.name"
    :detail="phoneAsked.detail"
    :items="[]"
    :cancel-label="WORDS.cancel"
    :done-label="phoneAsked.isSynced ? WORDS.removeFromPhone : WORDS.turnOnSync"
    :done-tone="phoneAsked.isSynced ? 'alarm' : undefined"
    @update:open="phoneAsked = null"
    @done="onPhoneDone(phoneAsked)"
  >
    <PageNote v-if="vaults.removal.value" tone="alarm" role="alert">{{ vaults.removal.value }}</PageNote>
  </ActionSheet>
  <ActionSheet
    v-if="cloudAsked"
    open
    :title="cloudAsked.name"
    :detail="WORDS.notOnPhone"
    :items="[]"
    :cancel-label="WORDS.cancel"
    :done-label="WORDS.turnOnSync"
    @update:open="cloudAsked = null"
    @done="onCloudDone(cloudAsked)"
  />
  <ActionSheet
    :open="isNaming"
    :title="WORDS.newVault"
    :items="[]"
    :cancel-label="WORDS.cancel"
    :done-label="WORDS.create"
    @update:open="onNaming"
    @done="onCreate"
  >
    <TextField v-model="newName" :label="WORDS.vaultName" is-selected-on-focus @enter="onCreate" />
  </ActionSheet>
</template>
