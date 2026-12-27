<script setup lang="ts">
import { ref } from 'vue'
import { ActionSheet, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import type { ThemeMode } from '@/entities/theme'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ themeName: string; mode: ThemeMode; isDisabled: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: []; choose: [mode: ThemeMode] }>()

/* --------------------------------- State ---------------------------------- */
const isOpen = ref(false)
const labels = { system: WORDS.automatic, dark: WORDS.on, light: WORDS.off }
const items = Object.entries(labels).map(([id, text]) => ({ id, text }))

/* -------------------------------- Handlers -------------------------------- */
function onChoose(id: string): void {
  if (id === 'system' || id === 'light' || id === 'dark') emit('choose', id)
}
</script>

<template>
  <SettingsGroup>
    <ValueRow
      :title="WORDS.theme"
      :value="themeName"
      data-testid="theme"
      @open="emit('open')"
    />
    <ValueRow
      :title="WORDS.darkMode"
      :value="labels[mode]"
      :is-static="isDisabled"
      data-testid="dark-mode"
      @open="isOpen = true"
    />
  </SettingsGroup>
  <ActionSheet
    v-model:open="isOpen"
    :title="WORDS.darkMode"
    :items="items"
    :current="mode"
    :cancel-label="WORDS.cancel"
    @act="onChoose"
  />
</template>
