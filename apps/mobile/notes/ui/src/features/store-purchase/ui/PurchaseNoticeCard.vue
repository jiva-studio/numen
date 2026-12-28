<script setup lang="ts">
/** Why a purchase gave no subscription, on a card; the text of Numen Account replaces that of the phone. */
import { NoticeCard } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import type { PurchaseNotice } from '../model/purchaseNotice'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ notice: PurchaseNotice }>()
</script>

<template>
  <NoticeCard
    :title="t(`purchase.${notice.reason}.title`)"
    :text="notice.message || t(`purchase.${notice.reason}.text`)"
  />
</template>
