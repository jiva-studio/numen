<script setup lang="ts">
/** What Numen Sync syncs besides the notes, each kind of data with its switch; without an identity, that one is needed. */
import { PageNote, SettingsGroup, SwitchRow } from '@numen/mobile-ui'
import type { SyncedData } from '@/entities/synced-vault'
import { t } from '@/shared/lib/t'
import type { SyncState } from '../../model/useSyncPage'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ sync: SyncState; hasNoIdentity: boolean; data: SyncedData }>()
</script>

<template>
  <PageNote v-if="hasNoIdentity && sync.stage.value === 'noIdentity'" is-intro>
    {{ t('settings.identity.noIdentity') }}
  </PageNote>
  <SettingsGroup
    v-else-if="sync.stage.value === 'identity' && data.rows.value.length > 0"
    :title="t('settings.sync.syncedData')"
  >
    <SwitchRow
      v-for="row in data.rows.value"
      :key="`${row.owner}/${row.id}`"
      :model-value="row.isOn"
      :title="row.title"
      @update:model-value="data.toggle(row, $event)"
    />
  </SettingsGroup>
</template>
