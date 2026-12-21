<script setup lang="ts">
/** The identity fingerprint of the phone, and "Link a new device", which shows the QR code of the phone. */
import { Button } from '@numen/ui'
import { DEVICE_LINK_WORDS } from '@/features/device-link'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ accountFingerprint: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ link: [] }>()
</script>

<template>
  <div class="identity-card">
    <section class="identity-card__facts">
      <span class="identity-card__label">{{ WORDS.identityFingerprint }}</span>
      <span class="identity-card__fingerprint">{{ accountFingerprint }}</span>
    </section>
    <Button
      class="identity-card__action"
      variant="outline"
      data-testid="link-device"
      @click="emit('link')"
    >
      {{ DEVICE_LINK_WORDS.linkNewDevice }}
    </Button>
  </div>
</template>

<style scoped>
.identity-card {
  display: flex;
  flex-direction: column;
  gap: 1.5rem;
}

.identity-card__facts {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  padding: 1rem;
  border-radius: var(--numen-radius);
  background: var(--numen-field-bg);
}

.identity-card__label {
  color: var(--numen-hushed);
  font-size: 0.8125rem;
}

.identity-card__fingerprint {
  font-family: var(--numen-font-mono);
  font-size: 0.9375rem;
  word-break: break-word;
}

.identity-card__action {
  inline-size: 100%;
  min-block-size: 3rem;
}
</style>
