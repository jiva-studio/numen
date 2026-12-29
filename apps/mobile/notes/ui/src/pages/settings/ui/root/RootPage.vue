<script setup lang="ts">
/**
 * The first page of the settings: what does not work, stacked, then the identity on a card of its own, and the other
 * sections in groups, each a row with its icon and its current value.
 */
import { computed, ref } from 'vue'
import { SettingsGroup, StatusStack, ValueRow } from '@numen/mobile-ui'
import type { Problem } from '@/features/problems'
import { t } from '@/shared/lib/t'
import type { Section } from '../../lib/settings'
import IdentityRow from './IdentityRow.vue'
import { ROOT_GROUPS } from './rootGroups'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  sections: readonly Section[]
  problems: readonly Problem[]
  values: Readonly<Partial<Record<string, string>>>
  hasNoIdentity: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: [section: string]
  'open-problem': [id: string]
  dismiss: [id: string]
}>()

/* --------------------------------- State ---------------------------------- */
const groups = computed(() =>
  ROOT_GROUPS.map(({ title, icons }) => ({
    title: title ? t(title) : '',
    rows: Object.entries(icons).flatMap(([id, icon]) => {
      const section = props.sections.find((one) => one.id === id)
      return section ? [{ id, icon, title: t(section.title), value: props.values[id] ?? '' }] : []
    }),
  })).filter((group) => group.rows.length > 0),
)
const isSpread = ref(false)
const cards = computed(() =>
  props.problems.map((one) => ({ ...one, isStatic: one.section === undefined })),
)
</script>

<template>
  <StatusStack
    v-model:spread="isSpread"
    :items="cards"
    :close-label="t('settings.dismiss')"
    :less-label="t('settings.showLess')"
    :get-more-label="(count: number) => t('settings.more', { count })"
    @open="emit('open-problem', $event)"
    @dismiss="emit('dismiss', $event)"
  />
  <IdentityRow
    class="root-page__identity"
    :code="values.account ?? ''"
    :is-missing="hasNoIdentity"
    @open="emit('open', 'account')"
  />
  <SettingsGroup v-for="group in groups" :key="group.rows[0]?.id" :title="group.title">
    <ValueRow
      v-for="row in group.rows"
      :key="row.id"
      :icon="row.icon"
      :title="row.title"
      :value="row.value"
      :data-testid="`settings-${row.id}`"
      @open="emit('open', row.id)"
    />
  </SettingsGroup>
</template>

<style scoped>
.root-page__identity {
  margin-block-end: 0.5rem;
}
</style>
