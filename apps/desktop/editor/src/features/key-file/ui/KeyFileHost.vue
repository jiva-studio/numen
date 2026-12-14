<script setup lang="ts">
/** Shows the question the key file asks: the passphrase that protects the keys, or the one that opens them. */
import type { KeyFileStore } from '@/entities/key-file'
import KeyFilePassphraseDialog from './KeyFilePassphraseDialog.vue'
import KeyFileUnlockDialog from './KeyFileUnlockDialog.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ keyFile: KeyFileStore }>()
</script>

<template>
  <KeyFilePassphraseDialog
    v-if="keyFile.request.value === 'passphrase'"
    :problem="keyFile.problem.value"
    :is-busy="keyFile.isBusy.value"
    @choose="keyFile.dialog.choose"
    @cancel="keyFile.dialog.cancel"
  />
  <KeyFileUnlockDialog
    v-else-if="keyFile.request.value === 'unlock'"
    :problem="keyFile.problem.value"
    :is-busy="keyFile.isBusy.value"
    @unlock="keyFile.dialog.unlock"
    @cancel="keyFile.dialog.cancel"
  />
</template>
