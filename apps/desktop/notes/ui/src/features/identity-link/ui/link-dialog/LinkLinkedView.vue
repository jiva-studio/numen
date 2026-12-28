<script setup lang="ts">
/** The end of a link on the host, in the place of the QR code: a check in a filled circle and the name of the device that is linked. */
import { Check } from '@lucide/vue'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ name: string }>()
</script>

<template>
  <div class="link-linked" role="status">
    <span class="link-linked__mark">
      <Check :size="32" :stroke-width="2.5" aria-hidden="true" />
    </span>
    <p class="link-linked__title">
      {{ name === '' ? t('link.deviceLinked') : t('link.namedLinked', { name }) }}
    </p>
  </div>
</template>

<style scoped>
.link-linked {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--numen-inset-wide);
  text-align: center;
}

.link-linked__mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  inline-size: 4rem;
  block-size: 4rem;
  border-radius: 50%;
  background: var(--numen-accent);
  color: var(--numen-accent-ink);
}

.link-linked__title {
  margin: 0;
  color: var(--numen-ink);
  font-size: var(--numen-text-3);
  font-weight: var(--numen-weight-semibold);
}
</style>
