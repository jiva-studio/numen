<script setup lang="ts">
/**
 * Features included with every Numen Sync plan.
 */
import { Check } from '@lucide/vue'
import { WORDS as words } from '../../words'
</script>

<template>
  <ul class="plan-included__list">
    <li v-for="item in words.planIncludes" :key="item.title" class="plan-included__item">
      <Check :size="14" class="plan-included__check" aria-hidden="true" />
      <span class="plan-included__body">
        <span class="plan-included__name">{{ item.title }}</span>
        <span class="plan-included__text">{{ item.text }}</span>
      </span>
    </li>
  </ul>
</template>
