<script setup lang="ts">
/**
 * The sheet of vaults that the avatar opens, listed each time it opens: the vaults of the phone with the open one
 * marked, the synced vaults that are not on the phone yet, and "New vault". The vault the core opened from a
 * choice is emitted as `opened`; a vault that does not open is emitted as `error` with the reason. `busy` is true
 * while a vault opens, when the vault on the screen is no longer the one the core serves.
 */
import { computed, watch } from 'vue'
import { ChoiceSheet } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { Vault, VaultApi } from '@/entities/vault'
import { getVaultSections } from '../lib/sections'
import { useVaultSwitch } from '../model/useVaultSwitch'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ vaults: VaultApi; openId: string }>()

const isOpen = defineModel<boolean>('open', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  opened: [vault: Vault]
  error: [text: string]
  busy: [isBusy: boolean]
}>()

/* --------------------------------- State ---------------------------------- */
const switcher = useVaultSwitch(props.vaults, (vault) => emit('opened', vault))
const sections = computed(() =>
  getVaultSections(switcher.vaults.value, switcher.synced.value, props.openId, WORDS),
)

/* --------------------------------- Hooks ---------------------------------- */
watch(isOpen, (open) => {
  if (open) runInBackground(switcher.load(), reportFailure)
})
watch(switcher.isBusy, (isBusy) => emit('busy', isBusy))
watch(switcher.problem, (text) => {
  if (text) emit('error', text)
})

/* -------------------------------- Handlers -------------------------------- */
function onChoose(id: string): void {
  runInBackground(switcher.choose(id), reportFailure)
}

function onCreate(): void {
  runInBackground(switcher.create(), reportFailure)
}
</script>

<template>
  <ChoiceSheet
    v-model:open="isOpen"
    :title="WORDS.vaults"
    :sections="sections"
    :action-label="WORDS.newVault"
    :current-label="WORDS.openNow"
    :away-label="WORDS.notOnPhone"
    @choose="onChoose"
    @act="onCreate"
  />
</template>
