<script setup lang="ts">
/**
 * Clickable row offering to start syncing the current unsynced vault.
 */
import { WORDS as words } from '../../words'
import VaultSquare from './VaultSquare.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  name: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'sync'): void
}>()

/* -------------------------------- Handlers -------------------------------- */
function onSync(): void {
  emit('sync')
}
</script>

<template>
  <li>
    <button type="button" class="vault-row vault-row--off sync-indicator__start" @click="onSync">
      <VaultSquare kind="off" status="" />
      <span class="vault-row__label">
        <span class="vault-row__name">{{ name }}</span>
        <span class="vault-row__line">{{ words.startSyncingHint }}</span>
      </span>
    </button>
  </li>
</template>
