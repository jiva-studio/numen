<script setup lang="ts">
/**
 * The plans to change to, of both periods, the current one marked. Choosing a plan emits it, and the card then asks
 * to confirm the switch.
 */
import { Button, Dialog } from '@numen/ui'
import type { PlanOffer } from '../lib/subscriptionView'
import { WORDS as words } from '../words'
import PlanPicker from './PlanPicker.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ offers: readonly PlanOffer[]; saving: string; currentId: string }>()

const emit = defineEmits<{
  (event: 'choose', offer: PlanOffer): void
  (event: 'cancel'): void
}>()
</script>

<template>
  <Dialog :label="words.changePlan" :close-label="words.closeDialog" @cancel="emit('cancel')">
    <div class="subscription__change">
      <PlanPicker
        :offers="offers"
        :saving="saving"
        :current-id="currentId"
        @choose="emit('choose', $event)"
      />
    </div>
    <template #actions>
      <Button variant="ghost" @click="emit('cancel')">{{ words.cancelSwitch }}</Button>
    </template>
  </Dialog>
</template>
