<script setup lang="ts">
/**
 * The row that cancels a subscription not bought in the store of this phone. It opens a sheet that says where to cancel,
 * and names the App Store only with `isNamed`: the App Store refuses an app that names another store.
 */
import { ref } from 'vue'
import { ActionSheet, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ isNamed: boolean }>()

/* --------------------------------- State ---------------------------------- */
const isOpen = ref(false)
</script>

<template>
  <SettingsGroup>
    <ValueRow :title="t('settings.subscription.cancel')" @open="isOpen = true" />
  </SettingsGroup>
  <ActionSheet
    v-model:open="isOpen"
    :title="t('settings.subscription.cancelQuestion')"
    :detail="
      isNamed
        ? t('settings.subscription.cancelInAppStore')
        : t('settings.subscription.cancelElsewhere')
    "
    :items="[]"
    :cancel-label="t('common.ok')"
  />
</template>
