<script setup lang="ts">
/**
 * The question the card asks before it deletes the cloud data of the identity: that the deletion cannot be undone,
 * what stays on the devices and how deletion affects the subscription.
 */
import { ConfirmDialog } from '@numen/ui'
import type { SubscriptionRole } from '../../types'
import { t } from '../../lib/t'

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
    :label="t('cloudData.delete')"
    :close-label="t('dialog.close')"
    :confirm-text="t('cloudData.delete')"
    :cancel-text="t('dialog.cancel')"
    @confirm="emit('confirm')"
    @cancel="emit('cancel')"
  >
    <div class="subscription__delete">
      <p>{{ t('cloudData.deleteWhen') }}</p>
      <p>{{ t('cloudData.deleteLocal') }}</p>
      <p v-if="role === 'owner'">{{ t('cloudData.deleteSubscription') }}</p>
      <p v-else-if="role === 'member'">{{ t('cloudData.deleteMemberKey') }}</p>
    </div>
  </ConfirmDialog>
</template>
