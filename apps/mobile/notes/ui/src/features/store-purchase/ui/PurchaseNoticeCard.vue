<script setup lang="ts">
/** Why a purchase gave no subscription, on a card; the text of Numen Account or the error of the store replaces that of the phone. */
import { NoticeCard } from '@numen/mobile-ui'
import type { StoreName } from '@/entities/subscription'
import { t } from '@/shared/lib/t'
import type { PurchaseNotice } from '../model/purchaseNotice'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ notice: PurchaseNotice; store: StoreName }>()
</script>

<template>
  <NoticeCard
    :title="t(`purchase.${notice.reason}.title`, { store })"
    :text="notice.message || t(`purchase.${notice.reason}.text`, { store })"
  />
</template>
