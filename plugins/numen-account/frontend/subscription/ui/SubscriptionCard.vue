<script setup lang="ts">
/**
 * The card of the subscription of the identity on the page "Identity and licenses", an island card that, when
 * there has never been a subscription, says what Numen Sync does and opens the dialog of the plans or the dialog of
 * the license key from its two links. With a subscription it shows rows of a bold name over a grey line: who pays,
 * the plan, the end of the paid period and the space used, with the actions in the "..." menu of the header. After a
 * failed payment it offers to update the payment method; a canceled subscription says when it ends and offers to renew it; an ended subscription says when the cloud deletes the
 * vaults and offers to renew its plan, another plan or a key, each in its dialog. While a payment is awaited, a layer
 * over the rows keeps them in place, says so and offers to stop waiting; while a plan change is sent, it says so.
 */
import { computed, onMounted, ref, watch } from 'vue'
import { ServerOff, Settings, TriangleAlert, UserRound } from '@lucide/vue'
import { CardAction, EmptyBlock, IslandCard } from '@numen/ui'
import { getOfferLine, START_PICK, type PlanOffer, type PlanPick } from '../lib/subscriptionView'
import { runAfterBackup, useSubscription } from '../model/subscription'
import { isChargedAgain, isPaymentFailed } from '../model/subscriptionAccount'
import { t } from '../../lib/t'
import AccountActions from './AccountActions.vue'
import BuyPlanDialog from './BuyPlanDialog.vue'
import LinkKeyDialog from './LinkKeyDialog.vue'
import SubscribeStart from './SubscribeStart.vue'
import SubscriptionActions from './SubscriptionActions.vue'
import SubscriptionRows from './SubscriptionRows.vue'
import SubscriptionWaiting from './SubscriptionWaiting.vue'
import type { SubscriptionCardProps } from './SubscriptionCard.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<SubscriptionCardProps>()

/* --------------------------------- State ---------------------------------- */
const { session, payment, offers, renewal, summary, accountData, start, run } =
  useSubscription(props)
const { problem } = session
const plansProblem = session.problems.plans
const { change, manage, unlink, openPage } = session.actions
const { status, billing, phase } = session.account
const { isChanging } = session
const { waiting, starting, startPurchase, cancel } = payment
const { buyOffers, canBuy, canChoosePlan, canLinkKey, changeOffers, currentOffer, saving } = offers
const { canManage, canUpdatePayment, canUnlink, canChange } = offers.actions
const { offer: renewOffer, canRenew, subscribeAgain } = renewal
const { view, planLine, planRow, usage, usedPercent, isFull, validity, billingLine } = summary
const { typed: typedKey, problem: keyProblem, isLinking, submit: submitKey } = session.key

const legal = computed(() => props.legal ?? [])
const hasSettingsAction = computed(
  () => status.value === 'unreachable' && props.openSettings !== undefined,
)
const isPaying = computed(() => waiting.value || starting.value)
const isBusy = computed(() => isPaying.value || isChanging.value)
const isEnded = computed(() => phase.value === 'readOnly' || phase.value === 'deleted')
const hasNote = computed(() => phase.value === 'grace' || isEnded.value)

/**
 * The dialogs an ended subscription opens: another plan and the license key. A failed payment closes the dialog of the
 * plans, because no plan can be bought then.
 */
const isChoosingAnother = ref(false)
const isLinkingKey = ref(false)
const anotherPick = ref<PlanPick>(START_PICK)
const isDeleted = computed(() => accountData?.state.isDeleted.value === true)
const isChosen = computed(() => billing.value.isChosen === true)
const canChangeAccount = computed(
  () => accountData !== undefined && status.value === 'ready' && isChosen.value && !isDeleted.value,
)

/**
 * The dialog of the plans stays open when the server turns out to be away while it loads, so it says why it has no plans.
 * A subscription that starts closes it, and so does one with a failed payment, because no plan can be bought then.
 */
const isChoosingPlan = ref(false)

/**
 * No subscription yet, or the account server not chosen on this device: the card shows what the subscription gives and
 * the two links in place of the plans and the key field. It stays while the dialog of the plans is open, so the choice it
 * records, an ended subscription it reveals or plans that load again do not swap the dialog for the plan rows.
 */
const isStart = computed(
  () =>
    status.value === 'ready' &&
    ((isChoosingPlan.value && canBuy.value) ||
      ((session.account.phase.value === 'none' || !isChosen.value) &&
        (canChoosePlan.value || canLinkKey.value))),
)

/** The plan picked in the dialog of the plans, kept here so it outlives the dialog drawn again while it is open. */
const planPick = ref<PlanPick>(START_PICK)
const isChoosingAway = computed(
  () => isChoosingPlan.value && !isStart.value && status.value === 'unreachable',
)

/** The problems of the card: inside the start block while it shows, under the rows otherwise. */
const problems = computed(() =>
  [
    status.value === 'ready' ? plansProblem.value : '',
    status.value === 'unreachable' ? '' : problem.value,
    accountData?.state.problem.value ?? '',
  ].filter((line) => line !== ''),
)

const currentLine = computed(() =>
  currentOffer.value === undefined ? planLine.value : getOfferLine(currentOffer.value),
)

/* --------------------------------- Hooks ---------------------------------- */
onMounted(() => run(start))
watch(isStart, (isShown) => {
  if (!isShown && status.value !== 'unreachable') isChoosingPlan.value = false
})
watch(
  () => isPaymentFailed(session.account),
  (isFailed) => {
    if (isFailed) isChoosingAnother.value = false
  },
)

/* -------------------------------- Handlers -------------------------------- */
function onBuy(offer: PlanOffer): void {
  isChoosingAnother.value = false
  run(() => runAfterBackup(props.requireBackup, () => startPurchase(offer.id)))
}

function onChooseAnother(): void {
  anotherPick.value = START_PICK
  isChoosingAnother.value = true
}

function onOpenPlans(): void {
  run(session.actions.openPlans)
}

function onLinkKey(): void {
  run(() => runAfterBackup(props.requireBackup, submitKey))
}

function onOpenPage(url: string): void {
  run(() => openPage(url))
}
</script>

<template>
  <IslandCard
    class="subscription"
    :title="t('subscription.title')"
    :aria-label="t('subscription.title')"
  >
    <template #aside>
      <span v-if="isDeleted" class="subscription__badge subscription__badge--warning">
        {{ t('cloudData.deletedBadge') }}
      </span>
      <span
        v-else-if="view.badge !== ''"
        class="subscription__badge"
        :class="`subscription__badge--${view.tone}`"
      >
        {{ view.badge }}
      </span>
      <CardAction
        v-if="!isDeleted && hasSettingsAction"
        is-primary
        :label="t('server.openSettings')"
        @click="props.openSettings?.()"
      >
        <Settings :size="14" aria-hidden="true" />
      </CardAction>
      <AccountActions
        v-if="!isDeleted"
        :key="session.server.value"
        v-slot="slotProps"
        :legal="legal"
        :has-account-actions="canChangeAccount"
        :can-manage="canManage"
        :can-change="canChange"
        :can-unlink="canUnlink"
        :is-exporting="accountData?.state.isExporting.value === true"
        :role="billing.role"
        :store="billing.store"
        :is-charged-again="isChargedAgain(session.account)"
        :offers="changeOffers"
        :saving="saving"
        :current-id="currentOffer?.id ?? ''"
        :current-line="currentLine"
        @change="run(() => change($event))"
        @manage="run(manage)"
        @unlink="run(unlink)"
        @open-page="onOpenPage"
        @export="run(() => accountData?.actions.exportData())"
        @delete="run(() => accountData?.actions.remove())"
      >
        <slot name="delete-dialog" v-bind="slotProps" />
      </AccountActions>
    </template>
    <div v-if="isDeleted" class="subscription__content">
      <p class="subscription__text">{{ t('cloudData.deleted') }}</p>
    </div>
    <div v-else class="subscription__content" :inert="isBusy || undefined" :aria-busy="isBusy">
      <p v-if="isFull" class="subscription__full">{{ t('storage.full') }}</p>
      <EmptyBlock v-if="status === 'unreachable'" :icon="ServerOff" :title="view.text" />
      <EmptyBlock v-else-if="status === 'failed'" :icon="TriangleAlert" :title="view.text" />
      <EmptyBlock
        v-else-if="status === 'noIdentity'"
        :icon="UserRound"
        :title="t('identity.none')"
        :text="view.text"
      />
      <SubscribeStart
        v-else-if="isStart"
        v-model:typed-key="typedKey"
        v-model:is-choosing-plan="isChoosingPlan"
        v-model:pick="planPick"
        :can-choose-plan="canChoosePlan"
        :can-link-key="canLinkKey"
        :offers="buyOffers"
        :saving="saving"
        :key-problem="keyProblem"
        :is-linking="isLinking"
        :plans-problem="plansProblem"
        :problems="problems"
        @buy="onBuy"
        @link-key="onLinkKey"
        @open-page="onOpenPage"
        @open-plans="onOpenPlans"
      />
      <p v-else-if="hasNote" class="subscription__note">{{ view.text }}</p>
      <p v-else-if="view.text !== ''" class="subscription__text">{{ view.text }}</p>
      <SubscriptionRows
        :billing-line="billingLine"
        :plan-line="isStart ? '' : planRow"
        :validity="validity"
        :usage="usage"
        :used-percent="usedPercent"
        :is-full="isFull"
      />
      <SubscriptionActions
        :can-update-payment="canUpdatePayment"
        :can-renew="canRenew"
        :is-ended="canBuy && isEnded && !isStart"
        :renew-offer="renewOffer"
        :has-buy-offers="buyOffers.length > 0"
        :can-link-key="canLinkKey"
        @manage="run(manage)"
        @subscribe-again="run(() => runAfterBackup(props.requireBackup, subscribeAgain))"
        @buy="onBuy"
        @choose-another="onChooseAnother"
        @link-key="isLinkingKey = true"
      />
    </div>
    <BuyPlanDialog
      v-if="isChoosingAway"
      v-model:pick="planPick"
      :offers="[]"
      :saving="saving"
      :problem="plansProblem === '' ? t('server.away') : plansProblem"
      @cancel="isChoosingPlan = false"
    />
    <BuyPlanDialog
      v-if="isChoosingAnother && isEnded && !isStart"
      v-model:pick="anotherPick"
      :offers="buyOffers"
      :saving="saving"
      :problem="plansProblem"
      @choose="onBuy"
      @cancel="isChoosingAnother = false"
    />
    <LinkKeyDialog
      v-if="isLinkingKey && canLinkKey && !isStart"
      v-model="typedKey"
      :problem="keyProblem"
      :is-linking="isLinking"
      @link="onLinkKey"
      @open-page="onOpenPage"
      @cancel="isLinkingKey = false"
    />
    <SubscriptionWaiting :is-paying="isPaying" :is-changing="isChanging" @cancel="cancel" />
    <template v-if="!isStart">
      <p v-for="(line, index) in problems" :key="index" role="alert" class="subscription__problem">
        {{ line }}
      </p>
    </template>
  </IslandCard>
</template>
