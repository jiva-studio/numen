<script setup lang="ts">
import { computed, type VNode } from 'vue'
/**
 * The vault list: one vault per row, each opened by the letter at the end of its
 * row for as many rows as the alphabet covers.
 */
import { FolderRoot } from '@lucide/vue'
import { WelcomeRow } from '../../welcome-row'
import { getFolderNotes } from '../../../lib/folders'
import { getVaultLetter } from '../../../lib/letters'
import { splitVaultName } from '../../../lib/vaultIcon'
import type { VaultRow } from '../../../model/welcome'
import type { Keystroke } from '@numen/ui'

const props = defineProps<{
  vaults: readonly VaultRow[]
}>()

defineEmits<{
  /** A vault on the list chosen. */
  (event: 'open', id: string): void
}>()

defineSlots<{
  /** How a vault on the list is drawn. */
  vault?(props: { vault: VaultRow }): VNode[]
}>()

const notes = computed(() => getFolderNotes(props.vaults))

const names = computed(() => props.vaults.map((one) => splitVaultName(one.name)))

const getVaultKeys = (pos: number, vault: VaultRow): Keystroke | undefined => {
  const letter = getVaultLetter(pos)
  if (!letter || vault.isWorking) return undefined
  return { icons: [], letter }
}
</script>

<template>
  <ul class="welcome-page__list">
    <li v-for="(one, at) in vaults" :key="one.id">
      <WelcomeRow
        class="welcome-page__row--vault"
        :icon="FolderRoot"
        :emoji="names[at]?.emoji"
        :text="names[at]?.label ?? one.name"
        :hint="one.path"
        :keys="getVaultKeys(at, one)"
        :is-disabled="one.isWorking"
        @click="$emit('open', one.id)"
      >
        <span v-if="notes.has(one.id)" class="welcome-page__folder">{{ notes.get(one.id) }}</span>
        <!-- What the window has to say about this one, drawn at the far end of
             its row. What that is belongs to the window. -->
        <slot name="vault" :vault="one" />
        <span v-if="one.detail" class="welcome-page__state">{{ one.detail }}</span>
      </WelcomeRow>
    </li>
  </ul>
</template>

<style scoped>
.welcome-page__list {
  --gap: 0.1rem;

  display: flex;
  flex-direction: column;
  gap: var(--gap);
  margin: 0;
  padding: 0;
  list-style: none;
}

/* The folder of a vault whose name another vault has, shown at the far end of the row, before
   what the window says of it and the letter. */
.welcome-page__folder {
  flex: 0 1 auto;
  min-inline-size: 0;
  max-inline-size: 8rem;
  overflow: hidden;
  color: var(--numen-edge-label);
  font-size: var(--numen-text-1);
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* The state that applies to one row and not to the other rows, shown at
   the far end of it. */
.welcome-page__state {
  flex: none;
  color: var(--numen-edge-label);
  font-size: var(--numen-text-1);
}

/* In the two-column layout, the rows between the heading and the
   footer are the one thing that scrolls. */
@container (max-height: 27.55rem) and (min-width: 45.4rem) {
  .welcome-page__list {
    min-block-size: 0;
    overflow-y: auto;
    overscroll-behavior: contain;
  }
}
</style>
