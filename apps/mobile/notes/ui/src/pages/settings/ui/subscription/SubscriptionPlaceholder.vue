<script setup lang="ts">
/**
 * A card of the subscription before the first answer: the rows of the current plan (`plan`) or of its management
 * (`actions`), empty and in their final size. It takes no tap and is hidden from a screen reader.
 */
import { SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ card: 'plan' | 'actions' }>()
</script>

<template>
  <SettingsGroup v-if="card === 'plan'" :title="WORDS.emptyLine" aria-hidden="true">
    <ValueRow :title="WORDS.emptyLine" is-static />
    <ValueRow :title="WORDS.emptyLine" is-static />
    <ValueRow :title="WORDS.emptyLine" :detail="WORDS.emptyLine" is-static />
  </SettingsGroup>
  <SettingsGroup v-else aria-hidden="true">
    <ValueRow v-for="row in 2" :key="row" :title="WORDS.emptyLine" is-static />
  </SettingsGroup>
</template>
