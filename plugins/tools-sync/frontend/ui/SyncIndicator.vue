<script setup lang="ts">
/**
 * The title bar item of Numen Sync: the badge with the state of all vaults, and the popover that lists
 * every synced vault with its state and, while it syncs, its progress. While Numen Sync is chosen and the vault
 * the window shows does not sync, an item says so and a click on it asks to sync the vault; the badge then shows
 * only where another vault syncs.
 */
import { computed } from 'vue'
import { Popover, Tooltip, useTooltip } from '@numen/ui'
import type { SyncState } from '../model/sync'
import { WORDS as words } from '../words'
import SyncBadge from './SyncBadge.vue'
import UnsyncedVault from './UnsyncedVault.vue'
import VaultRow from './VaultRow.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ state: SyncState }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ (event: 'sync'): void }>()

/* --------------------------------- State ---------------------------------- */
const tip = useTooltip()
const isUnsynced = computed(() => props.state.currentVault.unsynced.value !== null)
const hasBadge = computed(
  () =>
    props.state.phase.value !== 'hidden' &&
    !(isUnsynced.value && props.state.rows.value.length === 0),
)
</script>

<template>
  <span class="sync-indicator-group">
    <UnsyncedVault v-if="isUnsynced" @sync="emit('sync')" />
    <Popover
      v-if="hasBadge"
      class="sync-indicator"
      trigger-class="sync-indicator__trigger"
      :title="words.vaultsTitle"
    >
      <template #trigger>
        <SyncBadge :phase="props.state.phase.value" :reason="props.state.reason.value" />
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
            <p v-if="props.state.rows.value.length === 0" class="sync-indicator__empty">
              {{ words.noVaultsTitle }}
            </p>
            <ul v-else class="sync-card__list">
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
              />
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
  </span>
</template>
