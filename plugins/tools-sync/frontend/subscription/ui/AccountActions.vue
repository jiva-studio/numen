<script setup lang="ts">
/**
 * The "..." menu of the subscription card header and the questions its items ask: the plans to change to, the
 * confirmation of the chosen plan, of the unlinking of the key and of the deletion of the cloud data. It holds which
 * question is open and the plan waiting for the confirmation, and emits what the person confirmed. A subscription paid
 * by the owner of a license key offers no plan action but Unlink key.
 */
import { computed, ref } from 'vue'
import { getStartPeriod, type PlanOffer, type PlanPick } from '../lib/subscriptionView'
import type { AccountActionsProps } from './AccountActions.types'
import AccountMenu from './AccountMenu.vue'
import BuyPlanDialog from './BuyPlanDialog.vue'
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
const changePick = ref<PlanPick>({ period: 'month', size: '' })

/** The plan chosen in "Change plan" that waits for the person to confirm the switch. */
const pendingOffer = ref<PlanOffer | undefined>(undefined)

const isKeyMember = computed(() => props.role === 'member')
const canChange = computed(() => props.canChange && !isKeyMember.value)
const canManage = computed(() => props.canManage && !isKeyMember.value)
const hasMenu = computed(
  () =>
    props.hasAccountActions ||
    props.canUnlink ||
    canChange.value ||
    canManage.value ||
    props.legal.length > 0,
)

/* -------------------------------- Handlers -------------------------------- */
function onOpenChange(): void {
  changePick.value = { period: getStartPeriod(props.offers, props.currentId), size: '' }
  isChoosingChange.value = true
}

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

function onCancelDelete(): void {
  isConfirmingDelete.value = false
}
</script>

<template>
  <AccountMenu
    v-if="hasMenu"
    :has-account-actions="hasAccountActions"
    :can-change="canChange"
    :can-manage="canManage"
    :can-unlink="canUnlink"
    :legal="legal"
    :is-exporting="isExporting"
    @change="onOpenChange"
    @manage="emit('manage')"
    @unlink="isConfirmingUnlink = true"
    @open-legal="emit('open-page', $event.url)"
    @export="emit('export')"
    @delete="isConfirmingDelete = true"
  />
  <slot
    v-if="isConfirmingDelete"
    name="delete-dialog"
    :role="role"
    :on-confirm="onConfirmDelete"
    :on-cancel="onCancelDelete"
  />
  <UnlinkKeyDialog
    v-if="isConfirmingUnlink"
    @confirm="onConfirmUnlink"
    @cancel="isConfirmingUnlink = false"
  />
  <BuyPlanDialog
    v-if="isChoosingChange && canChange"
    v-model:pick="changePick"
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
