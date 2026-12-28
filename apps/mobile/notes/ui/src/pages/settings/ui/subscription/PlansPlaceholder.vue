<script setup lang="ts">
/** The plans before Google told their prices: a skeleton for each, hidden from a screen reader. */
import { SettingsGroup } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import SkeletonRow from './SkeletonRow.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ count: number }>()
</script>

<template>
  <SettingsGroup :title="t('settings.subscription.choosePlan')" aria-hidden="true">
    <SkeletonRow
      v-for="row in count"
      :key="row"
      name-width="4rem"
      detail-width="11rem"
      value-width="6rem"
    />
  </SettingsGroup>
</template>
