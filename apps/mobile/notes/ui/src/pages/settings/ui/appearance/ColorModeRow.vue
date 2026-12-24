<script setup lang="ts">
import { ref } from 'vue'
import { ActionSheet, ValueRow } from '@numen/mobile-ui'
import type { ThemeMode } from '@/entities/theme'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ mode: ThemeMode; isDisabled: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ choose: [mode: ThemeMode] }>()

/* --------------------------------- State ---------------------------------- */
const isOpen = ref(false)
const labels = { system: WORDS.automatic, light: WORDS.light, dark: WORDS.dark }
const items = Object.entries(labels).map(([id, text]) => ({ id, text }))

/* -------------------------------- Handlers -------------------------------- */
function onChoose(id: string): void {
  if (id === 'system' || id === 'light' || id === 'dark') emit('choose', id)
}
</script>

<template>
  <ValueRow
    :title="WORDS.colorMode"
    :value="labels[mode]"
    :is-static="isDisabled"
    data-testid="color-mode"
    @open="isOpen = true"
  />
  <ActionSheet
    v-model:open="isOpen"
    :title="WORDS.colorMode"
    :items="items"
    :current="mode"
    :cancel-label="WORDS.cancel"
    @act="onChoose"
  />
</template>
