<script setup lang="ts">
/**
 * The card "Shared folders" of the plugin's settings: the folders this identity shares with the devices that
 * read them, and the folders other people share with this identity. It only lists; a folder is shared from the
 * file tree and a shared folder is accepted by a command.
 */
import { CloudOff, FolderOpen, UserRound } from '@lucide/vue'
import { Button, ConfirmDialog, EmptyBlock, IslandCard, type MenuItem } from '@numen/ui'
import type { DeviceRow, GivenRow, SharesView } from '../model/shares'
import { SHARING_WORDS } from '../lib/sharingWords'
import { WORDS } from '../../words'
import GivenSharesList from './GivenSharesList.vue'
import ReceivedSharesList from './ReceivedSharesList.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ view: SharesView; openIdentity?: (() => void) | undefined }>()

/* --------------------------------- State ---------------------------------- */
const words = { ...WORDS, ...SHARING_WORDS }
const ITEMS: readonly MenuItem[] = [{ id: 'stop', text: words.stopSharing, group: 'danger' }]
const LEAVE_ITEMS: readonly MenuItem[] = [{ id: 'leave', text: words.leaveShare, group: 'danger' }]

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
  <IslandCard
    class="sync-card"
    :title="words.sharedFoldersTitle"
    :aria-label="words.sharedFoldersTitle"
  >
    <p v-if="view.error !== ''" class="sync-card__note sync-card__note--alarm" role="alert">
      {{ view.error }}
    </p>
    <EmptyBlock
      v-if="view.loadFailure?.kind === 'noIdentity'"
      :icon="UserRound"
      :title="view.loadFailure.text"
    >
      <Button v-if="props.openIdentity !== undefined" @click="onOpenIdentity">
        {{ words.createIdentity }}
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
      :title="words.noSharedTitle"
      :text="words.noSharedText"
    />
    <template v-if="view.loadFailure === null && view.gives.length > 0">
      <h3 class="sync-card__group">{{ words.sharedByYou }}</h3>
      <p class="sync-card__lead">{{ words.sharedByYouText }}</p>
      <GivenSharesList :rows="view.gives" :items="ITEMS" @stop="onStop" @remove="onRemove" />
    </template>
    <template v-if="view.loadFailure === null && view.receives.length > 0">
      <h3 class="sync-card__group">{{ words.sharedWithYou }}</h3>
      <p class="sync-card__lead">{{ words.sharedWithYouText }}</p>
      <ReceivedSharesList :rows="view.receives" :items="LEAVE_ITEMS" @leave="view.askLeave" />
    </template>
    <ConfirmDialog
      v-if="view.pendingLeave !== null"
      :label="words.leaveTitle"
      :close-label="words.closeDialog"
      :text="words.leaveText"
      :confirm-text="words.leaveShare"
      :cancel-text="words.cancel"
      @confirm="onConfirmLeave"
      @cancel="view.cancelLeave"
    />
  </IslandCard>
</template>
