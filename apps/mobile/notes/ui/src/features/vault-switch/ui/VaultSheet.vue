<script setup lang="ts">
/**
 * The sheet of vaults that the avatar opens, listed each time it opens: the vaults of the phone with the open one
 * marked, the synced vaults that are not on the phone yet, and "New vault", under the Numen Sync row, which
 * offers to turn sync on, or says it is on, and emits `open-sync`. The vault the core opened from a
 * choice is emitted as `opened`; a vault that does not open is emitted as `error` with the reason. `busy` is true
 * while a vault opens, when the vault on the screen is no longer the one the core serves.
 */
import { computed, watch } from 'vue'
import { ChevronRight, Cloud, CloudCheck } from '@lucide/vue'
import { ChoiceSheet } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { IdentityApi } from '@/entities/identity'
import type { Vault, VaultApi } from '@/entities/vault'
import { getVaultSections } from '../lib/sections'
import { useVaultSwitch } from '../model/useVaultSwitch'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ vaults: VaultApi; identity: IdentityApi; openId: string }>()

const isOpen = defineModel<boolean>('open', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  opened: [vault: Vault]
  error: [text: string]
  busy: [isBusy: boolean]
  'open-sync': []
}>()

/* --------------------------------- State ---------------------------------- */
const switcher = useVaultSwitch(props.vaults, props.identity, (vault) => emit('opened', vault))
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
    <template #head="{ close }">
      <button
        type="button"
        class="vault-sheet__sync"
        :class="{ 'vault-sheet__sync--off': !switcher.isLinked.value }"
        data-testid="open-sync"
        @click="onOpenSync(close)"
      >
        <span class="vault-sheet__lead">
          <CloudCheck v-if="switcher.isLinked.value" :size="20" aria-hidden="true" />
          <Cloud v-else :size="20" aria-hidden="true" />
        </span>
        <span class="vault-sheet__text">
          <span class="vault-sheet__name">{{ switcher.isLinked.value ? WORDS.sync : WORDS.turnOnSync }}</span>
          <span class="vault-sheet__hint">{{ switcher.isLinked.value ? WORDS.syncOn : WORDS.turnOnSyncHint }}</span>
        </span>
        <ChevronRight class="vault-sheet__go" :size="18" aria-hidden="true" />
      </button>
    </template>
  </ChoiceSheet>
</template>

<style scoped>
.vault-sheet__sync {
  display: flex;
  gap: 0.75rem;
  align-items: center;
  box-sizing: border-box;
  inline-size: 100%;
  min-block-size: var(--numen-sheet-row);
  padding: 0.5rem 0.75rem;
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

.vault-sheet__lead {
  display: grid;
  flex: none;
  place-items: center;
  inline-size: var(--numen-sheet-lead);
  color: var(--numen-accent);
}

.vault-sheet__text {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-inline-size: 0;
}

.vault-sheet__name {
  font-weight: var(--numen-weight-semibold);
}

.vault-sheet__sync--off .vault-sheet__name {
  color: var(--numen-accent);
}

.vault-sheet__hint,
.vault-sheet__go {
  flex: none;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}
</style>
