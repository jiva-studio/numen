<script setup lang="ts">
/**
 * The title bar item of Numen Sync: the badge with the state of all vaults, and the popover that lists
 * every synced vault with its state and, while it syncs, its progress; a vault whose removals wait for an answer offers
 * Remove the files, asked first, and Keep the files. While Numen Sync is chosen and the vault
 * the window shows does not sync, the item says "Not syncing" in place of the badge, and the popover lists that vault
 * first with "Click to start syncing": a click on it asks to sync the vault, and the vault then shows as the others.
 */
import { computed, shallowRef } from 'vue'
import { Button, Popover, Tooltip, useTooltip } from '@numen/ui'
import type { DeletionsChoice } from '../api/vaults'
import type { SyncState } from '../model/sync'
import type { VaultRow as Row } from '../model/vaultRow'
import { WORDS as words } from '../../words'
import RemoveFilesDialog from './RemoveFilesDialog.vue'
import SyncBadge from './SyncBadge.vue'
import VaultRow from './VaultRow.vue'
import VaultSquare from './VaultSquare.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ state: SyncState }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'sync'): void
  (event: 'resolve', vaultId: string, pauseId: string, choice: DeletionsChoice): void
}>()

/* --------------------------------- State ---------------------------------- */
const tip = useTooltip()
const pendingRemoval = shallowRef<Row | null>(null)
const unsynced = computed(() => props.state.currentVault.unsynced.value)
const isShown = computed(() => unsynced.value !== null || props.state.phase.value !== 'hidden')

/* -------------------------------- Handlers -------------------------------- */
function onConfirmRemove(): void {
  const row = pendingRemoval.value
  pendingRemoval.value = null
  if (row !== null) emit('resolve', row.id, row.pauseId, 'remove')
}
</script>

<template>
  <span class="sync-indicator-group">
    <Popover
      v-if="isShown"
      class="sync-indicator"
      trigger-class="sync-indicator__trigger"
      :title="words.vaultsTitle"
    >
      <template #trigger>
        <span v-if="unsynced !== null" class="unsynced-vault">
          <VaultSquare kind="off" status="" />
          <span class="unsynced-vault__label">{{ words.notSyncing }}</span>
        </span>
        <SyncBadge v-else :phase="props.state.phase.value" :reason="props.state.reason.value" />
      </template>
      <template #default="{ close }">
        <div class="sync-indicator__popover">
          <div class="sync-indicator__header">
            <span class="sync-indicator__title">{{ words.vaultsTitle }}</span>
            <button
              type="button"
              class="sync-indicator__close-btn"
              :aria-label="words.close"
              @mouseenter="tip.open($event, words.close)"
              @mouseleave="tip.close"
              @focus="tip.open($event, words.close)"
              @blur="tip.close"
              @click="close"
            >
              ✕
            </button>
          </div>
          <div class="sync-indicator__body">
            <p
              v-if="props.state.rows.value.length === 0 && unsynced === null"
              class="sync-indicator__empty"
            >
              {{ words.noVaultsTitle }}
            </p>
            <ul v-else class="sync-card__list">
              <li v-if="unsynced !== null">
                <button
                  type="button"
                  class="vault-row vault-row--off sync-indicator__start"
                  @click="emit('sync')"
                >
                  <VaultSquare kind="off" status="" />
                  <span class="vault-row__label">
                    <span class="vault-row__name">{{ unsynced.name }}</span>
                    <span class="vault-row__line">{{ words.startSyncingHint }}</span>
                  </span>
                </button>
              </li>
              <VaultRow
                v-for="row in props.state.rows.value"
                :key="row.id"
                :name="row.name"
                :kind="row.kind"
                :status="row.status"
                :qualifier="row.qualifier"
                :facts="row.facts"
                :is-transferring="row.isTransferring"
                :progress="row.progress"
              >
                <template v-if="row.canResolve" #actions>
                  <Button variant="outline" size="small" @click="pendingRemoval = row">
                    {{ words.removeFiles }}
                  </Button>
                  <Button
                    variant="ghost"
                    size="small"
                    @click="emit('resolve', row.id, row.pauseId, 'keep')"
                  >
                    {{ words.keepFiles }}
                  </Button>
                </template>
              </VaultRow>
            </ul>
          </div>
          <Teleport to="body">
            <Tooltip v-if="tip.at.value && tip.text.value" :id="tip.id" :at="tip.at.value">
              {{ tip.text.value }}
            </Tooltip>
          </Teleport>
        </div>
      </template>
    </Popover>
    <RemoveFilesDialog
      v-if="pendingRemoval !== null"
      :name="pendingRemoval.name"
      @confirm="onConfirmRemove"
      @cancel="pendingRemoval = null"
    />
  </span>
</template>
