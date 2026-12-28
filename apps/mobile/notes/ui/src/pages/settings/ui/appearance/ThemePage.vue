<script setup lang="ts">
/** The themes, each with a swatch drawn in it, under a field that finds one; the theme of Numen comes first. */
import { computed } from 'vue'
import { SearchableChoices, ThemeSwatch } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import type { ThemeChoice } from '../../model/themeChoice'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ themes: ThemeChoice }>()

/* --------------------------------- State ---------------------------------- */
const items = computed(() => [
  { id: '', text: t('settings.appearance.systemTheme') },
  ...props.themes.list.map((one) => ({ id: one.id, text: one.name })),
])
</script>

<template>
  <SearchableChoices
    :model-value="themes.current.value"
    :label="t('settings.appearance.findTheme')"
    :items="items"
    @update:model-value="themes.choose"
  >
    <template #lead="{ id }">
      <ThemeSwatch :data-numen-theme="id || 'numen'" />
    </template>
  </SearchableChoices>
</template>
