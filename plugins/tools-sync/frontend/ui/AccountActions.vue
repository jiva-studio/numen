<script setup lang="ts">
/**
 * The actions of the subscription card header, "Change plan" and "Manage subscription" as buttons and the others
 * in the "..." menu, and the questions they ask: the plans to change to, the confirmation
 * of the chosen plan, of the unlinking of the key and of the deletion of the cloud data. It holds which question is
 * open and the plan waiting for the confirmation, and emits what the person confirmed.
 */
import { computed, ref } from 'vue'
import { ArrowLeftRight, WalletCards } from '@lucide/vue'
import { CardAction } from '@numen/ui'
import { WORDS as words } from '../words'
import type { PlanOffer } from '../lib/subscriptionView'
import type { AccountActionsProps } from './AccountActions.types'
import AccountMenu from './AccountMenu.vue'
import ChangePlanDialog from './ChangePlanDialog.vue'
import DeleteCloudDataDialog from './DeleteCloudDataDialog.vue'
import SwitchPlanDialog from './SwitchPlanDialog.vue'
import UnlinkKeyDialog from './UnlinkKeyDialog.vue'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<AccountActionsProps>()

const emit = defineEmits<{
  (event: 'change', offerId: string): void
  (event: 'manage'): void
  (event: 'unlink'): void
  (event: 'open-page', url: string): void
  (event: 'export'): void
  (event: 'delete'): void
}>()

/* --------------------------------- State ---------------------------------- */
const isChoosingChange = ref(false)
const isConfirmingUnlink = ref(false)
const isConfirmingDelete = ref(false)

/** The plan chosen in "Change plan" that waits for the person to confirm the switch. */
const pendingOffer = ref<PlanOffer | undefined>(undefined)

const hasMenu = computed(() => props.hasAccountActions || props.canUnlink || props.legal.length > 0)

/* -------------------------------- Handlers -------------------------------- */
function onChoosePlan(offer: PlanOffer): void {
  isChoosingChange.value = false
  pendingOffer.value = offer
}

function onConfirmSwitch(): void {
  const offer = pendingOffer.value
  pendingOffer.value = undefined
  if (offer !== undefined) emit('change', offer.id)
}

function onConfirmUnlink(): void {
  isConfirmingUnlink.value = false
  emit('unlink')
}

function onConfirmDelete(): void {
  isConfirmingDelete.value = false
  emit('delete')
}
</script>

<template>
  <CardAction
    v-if="canChange"
    is-primary
    :label="words.changePlan"
    @click="isChoosingChange = true"
  >
    <ArrowLeftRight :size="14" aria-hidden="true" />
  </CardAction>
  <CardAction v-if="canManage" is-primary :label="words.manageSubscription" @click="emit('manage')">
    <WalletCards :size="14" aria-hidden="true" />
  </CardAction>
  <AccountMenu
    v-if="hasMenu"
    :has-account-actions="hasAccountActions"
    :can-unlink="canUnlink"
    :legal="legal"
    :is-exporting="isExporting"
    @unlink="isConfirmingUnlink = true"
    @open-legal="emit('open-page', $event.url)"
    @export="emit('export')"
    @delete="isConfirmingDelete = true"
  />
  <DeleteCloudDataDialog
    v-if="isConfirmingDelete"
    :role="role"
    @confirm="onConfirmDelete"
    @cancel="isConfirmingDelete = false"
  />
  <UnlinkKeyDialog
    v-if="isConfirmingUnlink"
    @confirm="onConfirmUnlink"
    @cancel="isConfirmingUnlink = false"
  />
  <ChangePlanDialog
    v-if="isChoosingChange && canChange"
    :offers="offers"
    :saving="saving"
    :current-id="currentId"
    @choose="onChoosePlan"
    @cancel="isChoosingChange = false"
  />
  <SwitchPlanDialog
    v-if="pendingOffer && canChange"
    :offer="pendingOffer"
    :current-line="currentLine"
    @confirm="onConfirmSwitch"
    @cancel="pendingOffer = undefined"
  />
</template>
