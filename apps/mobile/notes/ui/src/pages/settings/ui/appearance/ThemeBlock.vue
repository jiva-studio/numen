<script setup lang="ts">
import { computed, ref } from 'vue'
import { ActionSheet, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import type { ThemeMode } from '@/entities/theme'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ themeName: string; mode: ThemeMode; isDisabled: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: []; choose: [mode: ThemeMode] }>()

/* --------------------------------- State ---------------------------------- */
const isOpen = ref(false)
const labels = computed(() => ({
  system: t('settings.automatic'),
  dark: t('settings.appearance.on'),
  light: t('settings.appearance.off'),
}))
const items = computed(() => Object.entries(labels.value).map(([id, text]) => ({ id, text })))

/* -------------------------------- Handlers -------------------------------- */
function onChoose(id: string): void {
  if (id === 'system' || id === 'light' || id === 'dark') emit('choose', id)
}
</script>

<template>
  <SettingsGroup>
    <ValueRow
      :title="t('settings.appearance.theme')"
      :value="themeName"
      data-testid="theme"
      @open="emit('open')"
    />
    <ValueRow
      :title="t('settings.appearance.darkMode')"
      :value="labels[mode]"
      :is-static="isDisabled"
      data-testid="dark-mode"
      @open="isOpen = true"
    />
  </SettingsGroup>
  <ActionSheet
    v-model:open="isOpen"
    :title="t('settings.appearance.darkMode')"
    :items="items"
    :current="mode"
    :cancel-label="t('settings.cancel')"
    @act="onChoose"
  />
</template>
