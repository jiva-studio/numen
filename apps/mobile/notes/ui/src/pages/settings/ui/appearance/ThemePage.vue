<script setup lang="ts">
/** The themes, each with a swatch drawn in it, under a field that finds one; the theme of Numen comes first. */
import { computed } from 'vue'
import { SearchableChoices, ThemeSwatch } from '@numen/mobile-ui'
import type { ThemeChoice } from '../../model/themeChoice'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ themes: ThemeChoice }>()

/* --------------------------------- State ---------------------------------- */
const items = computed(() => [
  { id: '', text: WORDS.systemTheme },
  ...props.themes.list.map((one) => ({ id: one.id, text: one.name })),
])
</script>

<template>
  <SearchableChoices
    :model-value="themes.current.value"
    :label="WORDS.findTheme"
    :items="items"
    @update:model-value="themes.choose"
  >
    <template #lead="{ id }">
      <ThemeSwatch :data-numen-theme="id || 'numen'" />
    </template>
  </SearchableChoices>
</template>
