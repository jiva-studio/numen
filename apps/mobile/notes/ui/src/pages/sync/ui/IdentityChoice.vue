<script setup lang="ts">
/**
 * The three ways to give the phone an identity: "Create identity", "Restore from words", and "Use existing", which reads
 * the QR code of another device with the camera.
 */
import { Button } from '@numen/ui'
import { DEVICE_LINK_WORDS } from '@/features/device-link'
import { WORDS } from '../words'

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ create: []; restore: []; 'use-existing': [] }>()
</script>

<template>
  <section class="identity-choice">
    <p class="identity-choice__lead">{{ WORDS.noIdentity }}</p>
    <Button class="identity-choice__action" data-testid="create-identity" @click="emit('create')">
      {{ WORDS.createIdentity }}
    </Button>
    <Button
      class="identity-choice__action"
      variant="outline"
      data-testid="restore-from-words"
      @click="emit('restore')"
    >
      {{ WORDS.restoreFromWords }}
    </Button>
    <Button
      class="identity-choice__action"
      variant="outline"
      data-testid="use-existing"
      @click="emit('use-existing')"
    >
      {{ DEVICE_LINK_WORDS.useExisting }}
    </Button>
  </section>
</template>

<style scoped>
.identity-choice {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.identity-choice__lead {
  margin: 0 0 0.5rem;
  color: var(--numen-hushed);
  line-height: var(--numen-line-height-relaxed);
}

.identity-choice__action {
  inline-size: 100%;
  min-block-size: 3rem;
}
</style>
