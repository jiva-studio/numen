<script setup lang="ts">
/**
 * Trigger badge shown in the title bar when the current vault is not syncing.
 */
import { WORDS as words } from '../../words'
import VaultSquare from './VaultSquare.vue'
</script>

<template>
  <span class="unsynced-vault">
    <VaultSquare kind="off" status="" />
    <span class="unsynced-vault__label">{{ words.notSyncing }}</span>
  </span>
</template>
