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
function getTitleId(row: VaultDataRow): string {
  return `${prefix}-${row.owner}-${row.id}`
}

function getDescriptionId(row: VaultDataRow): string {
  return `${getTitleId(row)}-description`
}
</script>

<template>
  <IslandCard
    v-if="rows.length > 0"
    class="sync-card"
    :title="t('data.title')"
    :aria-label="t('data.title')"
  >
    <div v-for="row in rows" :key="`${row.owner}/${row.id}`" class="sync-row vault-data-row">
      <div class="sync-row__label">
        <span :id="getTitleId(row)" class="sync-row__name">{{ row.title }}</span>
        <span :id="getDescriptionId(row)" class="sync-row__detail">{{ row.description }}</span>
      </div>
      <Switch
        :model-value="row.isOn"
        :aria-labelledby="getTitleId(row)"
        :aria-describedby="getDescriptionId(row)"
        @update:model-value="emit('toggle', row, $event)"
      />
    </div>
  </IslandCard>
</template>
