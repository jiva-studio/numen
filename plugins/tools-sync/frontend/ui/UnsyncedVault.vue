<script setup lang="ts">
/**
 * The title bar item of the vault the window shows while it does not sync: the square of a vault that does not sync
 * and the state word. A click asks to sync the vault. The chip opens no panel, so it is drawn anew after each click
 * to take the next one.
 */
import { ref } from 'vue'
import { Popover } from '@numen/ui'
import { WORDS as words } from '../words'
import VaultSquare from './VaultSquare.vue'

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ (event: 'sync'): void }>()

/* --------------------------------- State ---------------------------------- */
const clicks = ref(0)

/* -------------------------------- Handlers -------------------------------- */
function onOpen(): void {
  clicks.value += 1
  emit('sync')
}
</script>

<template>
  <Popover
    :key="clicks"
    class="unsynced-vault"
    trigger-class="unsynced-vault__trigger"
    :title="words.syncVault"
    :label="words.syncVaultHint"
    :has-panel="false"
    @open="onOpen"
  >
    <template #trigger>
      <VaultSquare kind="off" status="" />
      <span class="unsynced-vault__label">{{ words.notSyncing }}</span>
    </template>
  </Popover>
</template>
