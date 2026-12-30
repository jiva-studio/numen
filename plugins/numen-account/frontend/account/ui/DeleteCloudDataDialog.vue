<script setup lang="ts">
/**
 * The question the card asks before it deletes the cloud data of the identity: that the deletion cannot be undone,
 * what stays on the devices and how deletion affects the subscription. The server cannot cancel a subscription of the
 * App Store, so the owner of one that is charged again gets the page of Apple where it is cancelled, and the question
 * stays open.
 */
import { computed } from 'vue'
import { ConfirmDialog } from '@numen/ui'
import type { SubscriptionRole, SubscriptionStore } from '../../types'
import { t } from '../../lib/t'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{
  role?: SubscriptionRole | undefined
  store?: SubscriptionStore | undefined
  isChargedAgain: boolean
}>()

const emit = defineEmits<{
  (event: 'confirm'): void
  (event: 'cancel'): void
  (event: 'open-page', url: string): void
}>()

/* --------------------------------- State ---------------------------------- */
const APP_STORE_SUBSCRIPTIONS = 'https://apps.apple.com/account/subscriptions'
const isChargedByAppStore = computed(
  () => props.role === 'owner' && props.store === 'appStore' && props.isChargedAgain,
)
</script>

<template>
  <ConfirmDialog
    tone="danger"
    :label="t('cloudData.delete')"
    :close-label="t('dialog.close')"
    :confirm-text="t('cloudData.delete')"
    :cancel-text="t('dialog.cancel')"
    :secondary-text="isChargedByAppStore ? t('cloudData.manageInStore') : ''"
    @confirm="emit('confirm')"
    @cancel="emit('cancel')"
    @secondary="emit('open-page', APP_STORE_SUBSCRIPTIONS)"
  >
    <div class="subscription__delete">
      <p>{{ t('cloudData.deleteWhen') }}</p>
      <p>{{ t('cloudData.deleteLocal') }}</p>
      <p v-if="isChargedByAppStore">{{ t('cloudData.deleteAppStoreSubscription') }}</p>
      <p v-else-if="role === 'owner'">{{ t('cloudData.deleteSubscription') }}</p>
      <p v-else-if="role === 'member'">{{ t('cloudData.deleteMemberKey') }}</p>
    </div>
  </ConfirmDialog>
</template>
