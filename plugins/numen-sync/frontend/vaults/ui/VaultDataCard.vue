<script setup lang="ts">
/** What syncs beside the notes, one row with a switch for each kind of data. */
import { useId } from 'vue'
import { IslandCard, Switch } from '@numen/ui'
import { t } from '../../lib/t'
import type { VaultDataRow } from './VaultDataCard.types'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ rows: readonly VaultDataRow[] }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ toggle: [row: VaultDataRow, isOn: boolean] }>()

/* --------------------------------- State ---------------------------------- */
const prefix = useId()

/* -------------------------------- Helpers --------------------------------- */
function getTitleId(index: number): string {
  return `${prefix}-${index}-title`
}

function getDescriptionId(index: number): string {
  return `${prefix}-${index}-description`
}
</script>

<template>
  <IslandCard
    v-if="rows.length > 0"
    class="sync-card"
    :title="t('data.title')"
    :aria-label="t('data.title')"
  >
    <div
      v-for="(row, index) in rows"
      :key="`${row.owner}/${row.id}`"
      class="sync-row vault-data-row"
    >
      <div class="sync-row__label">
        <span :id="getTitleId(index)" class="sync-row__name">{{ row.title }}</span>
        <span :id="getDescriptionId(index)" class="sync-row__detail">{{ row.description }}</span>
      </div>
      <Switch
        :model-value="row.isOn"
        :aria-labelledby="getTitleId(index)"
        :aria-describedby="getDescriptionId(index)"
        @update:model-value="emit('toggle', row, $event)"
      />
    </div>
  </IslandCard>
</template>
