<script setup lang="ts">
import { t } from '@/shared/lib/t'
import SettingRow from '@/shared/ui/setting-row/SettingRow.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  details: readonly { readonly key: string; readonly label: string; readonly value: string }[]
}>()
</script>

<template>
  <SettingRow v-if="details.length" at="process-details" :name="t('settings.details')" detail="">
    <ul>
      <li v-for="entry in details" :key="entry.key">{{ entry.label }} · {{ entry.value }}</li>
    </ul>
  </SettingRow>
</template>
