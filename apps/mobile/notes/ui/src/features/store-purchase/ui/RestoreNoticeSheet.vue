<script setup lang="ts">
/** Why a restore gave no subscription, in a sheet that closes with OK; the text of Numen Account or the error of the store replaces that of the phone. */
import { ActionSheet } from '@numen/mobile-ui'
import type { StoreName } from '@/entities/subscription'
import { t } from '@/shared/lib/t'
import type { PurchaseNotice } from '../model/purchaseNotice'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ notice: PurchaseNotice; store: StoreName }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: [] }>()
</script>

<template>
  <ActionSheet
    open
    :title="t(`purchase.${notice.reason}.title`, { store })"
    :detail="notice.message || t(`purchase.${notice.reason}.text`, { store })"
    :items="[]"
    :cancel-label="t('common.ok')"
    @update:open="emit('close')"
  />
</template>
