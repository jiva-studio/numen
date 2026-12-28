<script setup lang="ts">
/** The end of a device row: its fingerprint, or a spinner while its removal is under way. */
import { Fingerprint, Spinner } from '@numen/ui'
import { t } from '@/shared/lib/t'

defineProps<{ fingerprint: string; isPending: boolean }>()
</script>

<template>
  <span
    v-if="isPending"
    class="device-trail__busy"
    role="status"
    :aria-label="t('devices.removing')"
  >
    <Spinner class="device-trail__spinner" />
  </span>
  <Fingerprint v-else class="device-trail__fingerprint" :value="fingerprint" is-short />
</template>

<style scoped>
.device-trail__busy {
  display: flex;
  flex: none;
  color: var(--numen-hushed);
}

.device-trail__spinner {
  --spinner-size: 1rem;
  --spinner-thickness: 0.125rem;
}

.device-trail__fingerprint {
  flex: none;
  color: var(--numen-hushed);
  font-size: 0.75rem;
}
</style>
