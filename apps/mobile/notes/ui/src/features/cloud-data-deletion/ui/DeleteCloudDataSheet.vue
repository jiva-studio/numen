<script setup lang="ts">
/**
 * The question before the cloud data is deleted: what is deleted, what stays, and what the deletion does to the
 * subscription. For a subscription the person has to cancel in the store of the phone it offers its management too,
 * which leaves the question open.
 */
import { ActionSheet } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import { t } from '@/shared/lib/t'
import type { CloudDataState } from '../model/useCloudData'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ cloudData: CloudDataState }>()

const isOpen = defineModel<boolean>('open', { required: true })

/* -------------------------------- Handlers -------------------------------- */
function onDelete(): void {
  runInBackground(props.cloudData.remove(), reportFailure)
}
</script>

<template>
  <ActionSheet
    v-model:open="isOpen"
    :title="t('settings.identity.deleteCloudData')"
    :detail="
      t('settings.identity.deleteCloudDataWarning', {
        role: cloudData.role.value,
        isChargedByAppStore: String(cloudData.isChargedByAppStore.value),
      })
    "
    :items="[]"
    :cancel-label="t('common.cancel')"
    :done-label="t('common.delete')"
    done-tone="alarm"
    :secondary-label="
      cloudData.canManageSubscription.value ? t('settings.subscription.manageInStore') : ''
    "
    @done="onDelete"
    @secondary="cloudData.manageSubscription"
  />
</template>
