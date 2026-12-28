<script setup lang="ts">
/**
 * Summary rows of a Numen Sync subscription: billing role, plan, validity, and storage usage.
 */
import { t } from '../../lib/t'
import StorageMeter from './StorageMeter.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  billingLine: string
  planLine: string
  validity?: { readonly label: string; readonly date: string } | undefined
  usage: string
  usedPercent: number
  isFull: boolean
}>()
</script>

<template>
  <div v-if="billingLine !== ''" class="subscription__row">
    <div class="subscription__label">
      <span class="subscription__name">{{ t('billing.title') }}</span>
      <span class="subscription__detail">{{ billingLine }}</span>
    </div>
  </div>
  <div v-if="planLine !== ''" class="subscription__row">
    <div class="subscription__label">
      <span class="subscription__name">{{ t('plan.title') }}</span>
      <span class="subscription__detail">{{ planLine }}</span>
    </div>
  </div>
  <div v-if="validity !== undefined" class="subscription__row">
    <div class="subscription__label">
      <span class="subscription__name">{{ validity.label }}</span>
      <span class="subscription__detail">{{ validity.date }}</span>
    </div>
  </div>
  <div v-if="usage !== ''" class="subscription__row">
    <div class="subscription__label">
      <span class="subscription__name">{{ t('storage.title') }}</span>
      <span v-if="!isFull" class="subscription__detail">{{ t('storage.detail') }}</span>
    </div>
    <div class="subscription__value">
      <StorageMeter :usage="usage" :used-percent="usedPercent" :is-full="isFull" />
    </div>
  </div>
</template>
