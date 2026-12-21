<script setup lang="ts">
/** The QR code of the link on this phone, and a spinner in its place until the account server gave the link a channel. */
import { QrCode, Spinner } from '@numen/ui'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ qrText: string }>()
</script>

<template>
  <div class="link-code">
    <QrCode v-if="qrText !== ''" :text="qrText" :label="WORDS.linkQr" />
    <Spinner v-else />
  </div>
</template>

<style scoped>
.link-code {
  display: flex;
  align-items: center;
  justify-content: center;
  min-block-size: 13.75rem;
}
</style>
