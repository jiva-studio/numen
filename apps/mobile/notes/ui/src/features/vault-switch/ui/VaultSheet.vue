<script setup lang="ts">
/**
 * The sheet of vaults that the avatar opens, listed each time it opens: the vaults of the phone with the open one
 * marked, the synced vaults that are not on the phone yet, "New vault", and the Numen Sync row, which shows whether
 * the phone is connected and emits `open-sync`. The vault the core opened from a
 * choice is emitted as `opened`; a vault that does not open is emitted as `error` with the reason. `busy` is true
 * while a vault opens, when the vault on the screen is no longer the one the core serves.
 */
import { computed, watch } from 'vue'
import { ChevronRight, Cloud } from '@lucide/vue'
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
  'open-sync': []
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

function onOpenSync(close: () => void): void {
  close()
  emit('open-sync')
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
  >
    <template #foot="{ close }">
      <div class="vault-sheet__rule" />
      <button type="button" class="vault-sheet__sync" data-testid="open-sync" @click="onOpenSync(close)">
        <Cloud class="vault-sheet__icon" :size="20" aria-hidden="true" />
        <span class="vault-sheet__name">{{ WORDS.sync }}</span>
        <span class="vault-sheet__state">{{ switcher.isLinked.value ? WORDS.syncOn : WORDS.syncOff }}</span>
        <ChevronRight class="vault-sheet__go" :size="18" aria-hidden="true" />
      </button>
    </template>
  </ChoiceSheet>
</template>

<style scoped>
.vault-sheet__rule {
  margin: 0.5rem 0.75rem;
  border-block-start: 1px solid var(--numen-rule);
}

.vault-sheet__sync {
  display: flex;
  gap: 0.75rem;
  align-items: center;
  box-sizing: border-box;
  inline-size: 100%;
  min-block-size: 3.25rem;
  padding: 0.625rem 0.75rem;
  border: 0;
  border-radius: var(--numen-radius-popup-item);
  background: transparent;
  color: var(--numen-ink);
  font: inherit;
  text-align: start;
  cursor: pointer;
}

.vault-sheet__sync:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}

.vault-sheet__icon {
  margin-inline: 0.375rem;
  color: var(--numen-accent);
}

.vault-sheet__name {
  flex: 1;
  font-weight: var(--numen-weight-semibold);
}

.vault-sheet__state,
.vault-sheet__go {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}
</style>
