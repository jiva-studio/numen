<script setup lang="ts">
/**
 * Features included with every Numen Sync plan.
 */
import { Check } from '@lucide/vue'
import { t } from '../../lib/t'

const ITEMS = ['sync', 'agent', 'devices', 'privacy', 'notes'] as const
</script>

<template>
  <ul class="plan-included__list">
    <li v-for="item in ITEMS" :key="item" class="plan-included__item">
      <Check :size="14" class="plan-included__check" aria-hidden="true" />
      <span class="plan-included__body">
        <span class="plan-included__name">{{ t(`plans.included.${item}.title`) }}</span>
        <span class="plan-included__text">{{ t(`plans.included.${item}.text`) }}</span>
      </span>
    </li>
  </ul>
</template>
