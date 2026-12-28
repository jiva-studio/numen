<script setup lang="ts">
/**
 * The card "Shared folders" of the plugin's settings: the folders this identity shares with the devices that
 * read them, and the folders other people share with this identity. It only lists; a folder is shared from the
 * file tree and a shared folder is accepted by a command.
 */
import { computed } from 'vue'
import { CloudOff, FolderOpen, UserRound } from '@lucide/vue'
import { Button, ConfirmDialog, EmptyBlock, IslandCard, type MenuItem } from '@numen/ui'
import type { DeviceRow, GivenRow, SharesView } from '../model/shares'
import { t } from '../../lib/t'
import GivenSharesList from './GivenSharesList.vue'
import ReceivedSharesList from './ReceivedSharesList.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ view: SharesView; openIdentity?: (() => void) | undefined }>()

/* --------------------------------- State ---------------------------------- */
const items = computed<readonly MenuItem[]>(() => [
  { id: 'stop', text: t('shares.stop'), group: 'danger' },
])
const leaveItems = computed<readonly MenuItem[]>(() => [
  { id: 'leave', text: t('leave.action'), group: 'danger' },
])

/* -------------------------------- Handlers -------------------------------- */
function onStop(row: GivenRow): void {
  props.view.stopSharing(row).catch(props.view.fail)
}

function onConfirmLeave(): void {
  props.view.confirmLeave().catch(props.view.fail)
}

function onRemove(row: GivenRow, device: DeviceRow): void {
  props.view.removeAccess(row, device).catch(props.view.fail)
}

function onOpenIdentity(): void {
  props.openIdentity?.()
}
</script>

<template>
  <IslandCard class="sync-card" :title="t('shares.title')" :aria-label="t('shares.title')">
    <p v-if="view.error !== ''" class="sync-card__note sync-card__note--alarm" role="alert">
      {{ view.error }}
    </p>
    <EmptyBlock
      v-if="view.loadFailure?.kind === 'noIdentity'"
      :icon="UserRound"
      :title="view.loadFailure.text"
    >
      <Button v-if="props.openIdentity !== undefined" @click="onOpenIdentity">
        {{ t('identity.create') }}
      </Button>
    </EmptyBlock>
    <EmptyBlock
      v-else-if="view.loadFailure !== null"
      :icon="CloudOff"
      :title="view.loadFailure.text"
    />
    <EmptyBlock
      v-else-if="view.gives.length === 0 && view.receives.length === 0"
      :icon="FolderOpen"
      :title="t('shares.none')"
      :text="t('shares.noneText')"
    />
    <template v-if="view.loadFailure === null && view.gives.length > 0">
      <h3 class="sync-card__group">{{ t('shares.given') }}</h3>
      <p class="sync-card__lead">{{ t('shares.givenText') }}</p>
      <GivenSharesList :rows="view.gives" :items="items" @stop="onStop" @remove="onRemove" />
    </template>
    <template v-if="view.loadFailure === null && view.receives.length > 0">
      <h3 class="sync-card__group">{{ t('shares.received') }}</h3>
      <p class="sync-card__lead">{{ t('shares.receivedText') }}</p>
      <ReceivedSharesList :rows="view.receives" :items="leaveItems" @leave="view.askLeave" />
    </template>
    <ConfirmDialog
      v-if="view.pendingLeave !== null"
      :label="t('leave.title')"
      :close-label="t('dialog.close')"
      :text="t('leave.text')"
      :confirm-text="t('leave.action')"
      :cancel-text="t('dialog.cancel')"
      @confirm="onConfirmLeave"
      @cancel="view.cancelLeave"
    />
  </IslandCard>
</template>
