<script setup lang="ts">
/** Why a restore gave no subscription, in a sheet that closes with OK; the text of Numen Account replaces that of the phone. */
import { computed } from 'vue'
import { ActionSheet } from '@numen/mobile-ui'
import type { PurchaseNotice } from '../model/purchaseNotice'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ notice: PurchaseNotice }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: [] }>()

/* --------------------------------- State ---------------------------------- */
const words = computed(() => WORDS.notices[props.notice.reason])
</script>

<template>
  <ActionSheet
    open
    :title="words.title"
    :detail="notice.message || words.text"
    :items="[]"
    :cancel-label="WORDS.ok"
    @update:open="emit('close')"
  />
</template>
