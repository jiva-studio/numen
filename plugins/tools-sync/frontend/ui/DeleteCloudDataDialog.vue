<script setup lang="ts">
/**
 * The question the card asks before it deletes the cloud data of the identity: that the deletion cannot be undone,
 * what stays on the devices and how deletion affects the subscription.
 */
import { ConfirmDialog } from '@numen/ui'
import type { SubscriptionRole } from '../api/subscription'
import { WORDS as words } from '../words'

/* ----------------------------- Props & Emits ------------------------------ */
defineProps<{ role?: SubscriptionRole | undefined }>()

const emit = defineEmits<{
  (event: 'confirm'): void
  (event: 'cancel'): void
}>()
</script>

<template>
  <ConfirmDialog
    tone="danger"
    :label="words.deleteQuestion"
    :close-label="words.closeDialog"
    :confirm-text="words.deleteConfirm"
    :cancel-text="words.deleteCancel"
    @confirm="emit('confirm')"
    @cancel="emit('cancel')"
  >
    <div class="subscription__delete">
      <p>{{ words.deleteWhen }}</p>
      <p>{{ words.deleteLocal }}</p>
      <p v-if="role === 'owner'">{{ words.deleteSubscription }}</p>
      <p v-else-if="role === 'member'">{{ words.deleteMemberKey }}</p>
    </div>
  </ConfirmDialog>
</template>
