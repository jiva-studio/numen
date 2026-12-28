<script setup lang="ts">
/** Why a restore gave no subscription, in a sheet that closes with OK; the text of Numen Account replaces that of the phone. */
import { ActionSheet } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import type { PurchaseNotice } from '../model/purchaseNotice'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ notice: PurchaseNotice }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: [] }>()
</script>

<template>
  <ActionSheet
    open
    :title="t(`purchase.${notice.reason}.title`)"
    :detail="notice.message || t(`purchase.${notice.reason}.text`)"
    :items="[]"
    :cancel-label="t('purchase.ok')"
    @update:open="emit('close')"
  />
</template>
