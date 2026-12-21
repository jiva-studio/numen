<script setup lang="ts">
/**
 * The vaults of Numen Sync: the vault of this phone with how it syncs, and the synced vaults of the identity in the
 * cloud. While the vault of the phone is not synced, a tap on it makes a new synced vault of it, and a tap on a vault
 * in the cloud syncs the vault of the phone with that one; each asks first in a sheet, and a vault in the cloud whose
 * notes differ asks again.
 */
import { computed, shallowRef } from 'vue'
import { ActionSheet, PageNote, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { RemoteVault } from '@/entities/synced-vault'
import type { SyncState } from '../../model/useSyncPage'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ sync: SyncState; vaultName: string }>()

/* --------------------------------- State ---------------------------------- */
const { connect, isConnectable, label } = props.sync.connection
const asked = shallowRef<RemoteVault | 'phone' | null>(null)
const cloud = computed(() => connect.remote.value.filter((one) => !one.isConnected))
const question = connect.confirmation.question
const isQuestionOpen = computed(() => question.value !== '')

/* -------------------------------- Handlers -------------------------------- */
function onQuestionOpen(isOpen: boolean): void {
  if (!isOpen) connect.confirmation.cancel()
}

function onConnect(): void {
  const one = asked.value
  asked.value = null
  if (one === 'phone') runInBackground(connect.connectNew(), reportFailure)
  else if (one) runInBackground(connect.connectExisting(one.remoteId), reportFailure)
}
</script>

<template>
  <PageNote v-if="sync.stage.value === 'noIdentity'">{{ WORDS.noIdentity }}</PageNote>
  <template v-else-if="sync.stage.value === 'identity'">
    <SettingsGroup :title="WORDS.onThisPhone">
      <ValueRow
        :title="vaultName"
        :detail="label || WORDS.notSynced"
        :is-static="!isConnectable"
        data-testid="phone-vault"
        @open="asked = 'phone'"
      />
    </SettingsGroup>
    <SettingsGroup v-if="cloud.length > 0" :title="WORDS.inTheCloud">
      <ValueRow
        v-for="vault in cloud"
        :key="vault.remoteId"
        :title="vault.name"
        :detail="WORDS.notOnPhone"
        :is-static="!isConnectable"
        data-testid="remote-vault"
        :data-vault-name="vault.name"
        @open="asked = vault"
      />
    </SettingsGroup>
    <PageNote v-if="connect.problem.value" tone="alarm" role="alert">{{ connect.problem.value }}</PageNote>
  </template>

  <ActionSheet
    v-if="asked"
    open
    :title="asked === 'phone' ? vaultName : asked.name"
    :detail="asked === 'phone' ? WORDS.notSynced : WORDS.connectHere"
    :items="[]"
    :cancel-label="WORDS.cancel"
    :done-label="WORDS.turnOnSync"
    @update:open="asked = null"
    @done="onConnect"
  />
  <ActionSheet
    :open="isQuestionOpen"
    :title="question"
    :items="[]"
    :cancel-label="WORDS.cancel"
    :done-label="WORDS.getAnyway"
    @update:open="onQuestionOpen"
    @done="connect.confirmation.confirm"
  />
</template>
