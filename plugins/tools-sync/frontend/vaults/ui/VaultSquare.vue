<script setup lang="ts">
/** The square of a vault: the icon of its state on a ground tinted with the state, named by the state word where one is given. */
import { computed } from 'vue'
import { Check, CircleAlert, CloudOff, RefreshCw } from '@lucide/vue'
import type { VaultRowKind } from '../model/vaultRow'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ kind: VaultRowKind; status: string }>()

/* --------------------------------- State ---------------------------------- */
const ICONS = { ok: Check, syncing: RefreshCw, off: CloudOff, conflict: CircleAlert } as const
const icon = computed(() => ICONS[props.kind])
</script>

<template>
  <span v-if="status === ''" class="vault-row__icon" aria-hidden="true">
    <component :is="icon" />
  </span>
  <span v-else class="vault-row__icon" role="img" :aria-label="status">
    <component :is="icon" aria-hidden="true" />
  </span>
</template>
