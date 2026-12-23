<script setup lang="ts">
/** Why a purchase gave no subscription, on a card; the text of Numen Account replaces that of the phone. */
import { computed } from 'vue'
import { NoticeCard } from '@numen/mobile-ui'
import type { PurchaseNotice } from '../model/purchaseNotice'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ notice: PurchaseNotice }>()

/* --------------------------------- State ---------------------------------- */
const words = computed(() => WORDS.notices[props.notice.reason])
</script>

<template>
  <NoticeCard :title="words.title" :text="notice.message || words.text" />
</template>
