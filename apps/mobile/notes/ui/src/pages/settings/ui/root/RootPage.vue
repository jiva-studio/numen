<script setup lang="ts">
/**
 * The first page of the settings: what does not work, stacked, then a group with the identity and the subscription
 * and a group with the other sections, each a row with its current value; the row of a value not known yet keeps its height.
 */
import { computed, ref } from 'vue'
import { SettingsGroup, StatusStack, ValueRow } from '@numen/mobile-ui'
import type { Problem } from '@/features/problems'
import type { Section } from '../../lib/settings'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  sections: readonly Section[]
  problems: readonly Problem[]
  details: Readonly<Record<string, string>>
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [section: string]; 'open-problem': [id: string]; dismiss: [id: string] }>()

/* --------------------------------- State ---------------------------------- */
const PERSONAL = ['account', 'subscription']
const parts = computed(() => [
  props.sections.filter((one) => PERSONAL.includes(one.id)),
  props.sections.filter((one) => !PERSONAL.includes(one.id)),
])
const isSpread = ref(false)
const cards = computed(() => props.problems.map((one) => ({ ...one, isStatic: one.section === undefined })))
</script>

<template>
  <StatusStack
    v-model:spread="isSpread"
    :items="cards"
    :close-label="WORDS.dismiss"
    :less-label="WORDS.showLess"
    :get-more-label="WORDS.more"
    @open="emit('open-problem', $event)"
    @dismiss="emit('dismiss', $event)"
  />
  <SettingsGroup v-for="part in parts" :key="part[0]?.id">
    <ValueRow
      v-for="one in part"
      :key="one.id"
      :title="one.title"
      :detail="(details[one.id] ?? one.detail) || WORDS.emptyLine"
      :data-testid="`settings-${one.id}`"
      @open="emit('open', one.id)"
    />
  </SettingsGroup>
</template>
