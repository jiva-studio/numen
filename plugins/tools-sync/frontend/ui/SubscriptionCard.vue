<script setup lang="ts">
/**
 * The card of the subscription of the identity on the page "Identity and licenses", an island card that, when
 * there has never been a subscription, says what Numen Sync does and opens the dialog of the plans or the dialog of
 * the license key from its two links; the plans that buy one on a click when a subscription ended; and the
 * rows of the plan, the end of the paid period and the space used with the actions to change or manage
 * it in the card header when there is. "Change plan" opens the plans, and a plan chosen there is changed to only
 * after the person confirms the switch. While a payment is awaited, a layer over the rows keeps them in place, says so and offers to
 * stop waiting.
 */
import { computed, onMounted, ref, watch } from 'vue'
import { ServerOff, Settings, TriangleAlert, UserRound } from '@lucide/vue'
import { Button, CardAction, EmptyBlock, IslandCard, Spinner } from '@numen/ui'
import {
  getOfferLine,
  RECOMMENDED_PICK,
  type PlanOffer,
  type PlanPick,
} from '../lib/subscriptionView'
import { useSubscription } from '../model/subscription'
import { WORDS as words } from '../words'
import AccountActions from './AccountActions.vue'
import BuyPlanDialog from './BuyPlanDialog.vue'
import SubscribeStart from './SubscribeStart.vue'
import PlanPicker from './PlanPicker.vue'
import type { SubscriptionCardProps } from './SubscriptionCard.types'
import './settings.css'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<SubscriptionCardProps>()

/* --------------------------------- State ---------------------------------- */
const { session, payment, offers, summary, accountData, start, run } = useSubscription(props)
const { problem, plansProblem } = session
const { change, manage, unlink, openPage } = session.actions
const { status, billing } = session.account
const { waiting, starting, startPurchase, cancel } = payment
const { buyOffers, canChoosePlan, canLinkKey, changeOffers, currentOffer, saving } = offers
const { canManage, canUnlink, canChange } = offers.actions
const { view, planLine, usage, usedPercent, isFull, validity } = summary
const { typed: typedKey, problem: keyProblem, isLinking, submit: submitKey } = session.key

const legal = computed(() => props.legal ?? [])
const hasSettingsAction = computed(
  () => status.value === 'unreachable' && props.openSettings !== undefined,
)
const isPaying = computed(() => waiting.value || starting.value)
const isDeleted = computed(() => accountData?.state.isDeleted.value === true)
const isSyncChosen = computed(() => billing.value.isSyncChosen === true)
const canChangeAccount = computed(
  () =>
    accountData !== undefined && status.value === 'ready' && isSyncChosen.value && !isDeleted.value,
)

/**
 * The dialog of the plans stays open when the server turns out to be away while it loads, so it says why it has no plans.
 * A subscription that starts closes it.
 */
const isChoosingPlan = ref(false)

/**
 * No subscription yet, or Numen Sync not chosen on this device: the card shows what Numen Sync does and the two links in
 * place of the plans and the key field. It stays while the dialog of the plans is open, so the choice of Numen Sync it
 * records, an ended subscription it reveals or plans that load again do not swap the dialog for the plan rows.
 */
const isStart = computed(
  () =>
    status.value === 'ready' &&
    ((isChoosingPlan.value && session.account.phase.value !== 'active') ||
      ((session.account.phase.value === 'none' || !isSyncChosen.value) &&
        (canChoosePlan.value || canLinkKey.value))),
)

/** The plan picked in the dialog of the plans, kept here so it outlives the dialog drawn again while it is open. */
const planPick = ref<PlanPick>(RECOMMENDED_PICK)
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

/* -------------------------------- Handlers -------------------------------- */
function onBuy(offer: PlanOffer): void {
  run(() => startPurchase(offer.id))
}

function onOpenPlans(): void {
  if (!isSyncChosen.value) run(session.actions.openPlans)
}

function onLinkKey(): void {
  run(submitKey)
}

function onOpenPage(url: string): void {
  run(() => openPage(url))
}
</script>

<template>
  <IslandCard
    class="subscription"
    :title="words.subscriptionTitle"
    :aria-label="words.subscriptionTitle"
  >
    <template #aside>
      <span v-if="isDeleted" class="subscription__badge subscription__badge--warning">
        {{ words.cloudDataDeletedBadge }}
      </span>
      <span
        v-else-if="view.badge !== ''"
        class="subscription__badge"
        :class="`subscription__badge--${view.tone}`"
      >
        {{ view.badge }}
      </span>
      <template v-if="!isDeleted">
        <CardAction
          v-if="hasSettingsAction"
          is-primary
          :label="words.openSettings"
          @click="props.openSettings?.()"
        >
          <Settings :size="14" aria-hidden="true" />
        </CardAction>
        <AccountActions
          :key="session.server.value"
          :legal="legal"
          :has-account-actions="canChangeAccount"
          :can-manage="canManage"
          :can-change="canChange"
          :can-unlink="canUnlink"
          :is-exporting="accountData?.state.isExporting.value === true"
          :role="billing.role"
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
        />
      </template>
    </template>
    <div v-if="isDeleted" class="subscription__content">
      <p class="subscription__text">{{ words.cloudDataDeletedText }}</p>
    </div>
    <div v-else class="subscription__content" :inert="isPaying || undefined" :aria-busy="isPaying">
      <p v-if="isFull" class="subscription__full">{{ words.cloudFull }}</p>
      <EmptyBlock v-if="status === 'unreachable'" :icon="ServerOff" :title="view.text" />
      <EmptyBlock v-else-if="status === 'failed'" :icon="TriangleAlert" :title="view.text" />
      <EmptyBlock
        v-else-if="status === 'noIdentity'"
        :icon="UserRound"
        :title="words.noIdentity"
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
        @open-docs="onOpenPage(words.keyDocsUrl)"
        @open-plans="onOpenPlans"
      />
      <p v-else-if="view.text !== ''" class="subscription__text">{{ view.text }}</p>
      <p v-if="status === 'ready' && billing.role === 'member'" class="subscription__text">
        {{ words.paidByBuyer }}
      </p>
      <div v-if="planLine !== ''" class="subscription__row">
        <div class="subscription__label">
          <span class="subscription__name">{{ words.planRow }}</span>
          <span class="subscription__detail">{{ planLine }}</span>
        </div>
      </div>
      <div v-if="validity !== undefined" class="subscription__row">
        <div class="subscription__label">
          <span class="subscription__name">{{ validity.label }}</span>
          <span class="subscription__detail">{{ validity.date }}</span>
        </div>
      </div>
      <div v-if="usage !== ''" class="subscription__row">
        <div class="subscription__label">
          <span class="subscription__name">{{ words.storageRow }}</span>
          <span v-if="!isFull" class="subscription__detail">{{ words.storageDetail }}</span>
        </div>
        <div class="subscription__value">
          <div class="subscription__meter" :class="{ 'subscription__meter--full': isFull }">
            <div
              role="progressbar"
              class="subscription__meter-bar"
              :aria-label="words.usagePercentName"
              aria-valuemin="0"
              aria-valuemax="100"
              :aria-valuenow="usedPercent"
            >
              <div class="subscription__meter-fill" :style="{ inlineSize: `${usedPercent}%` }" />
            </div>
            <span class="subscription__usage">{{ usage }}</span>
          </div>
        </div>
      </div>
      <PlanPicker
        v-if="buyOffers.length > 0 && !isStart"
        :offers="buyOffers"
        :saving="saving"
        @choose="onBuy"
      />
      <form v-if="canLinkKey && !isStart" class="subscription__key" @submit.prevent="onLinkKey">
        <div class="sync-field">
          <label class="sync-field__label" for="subscription-key">{{ words.haveKey }}</label>
          <div class="sync-field__line">
            <input
              id="subscription-key"
              v-model="typedKey"
              class="sync-field__input sync-field__input--code sync-field__input--key"
              type="text"
              autocomplete="off"
              autocapitalize="characters"
              spellcheck="false"
              :placeholder="words.keyPlaceholder"
              :aria-invalid="keyProblem !== ''"
            />
            <Button
              type="submit"
              class="sync-field__button--key"
              :disabled="isLinking || typedKey.trim() === ''"
            >
              {{ isLinking ? words.linkingKey : words.linkKey }}
            </Button>
          </div>
        </div>
        <p v-if="keyProblem !== ''" role="alert" class="subscription__problem">{{ keyProblem }}</p>
      </form>
    </div>
    <BuyPlanDialog
      v-if="isChoosingAway"
      v-model:pick="planPick"
      :offers="[]"
      :saving="saving"
      :problem="plansProblem === '' ? words.serverAway : plansProblem"
      @cancel="isChoosingPlan = false"
    />
    <div v-if="isPaying" class="subscription__waiting">
      <p role="status" class="subscription__waiting-text">
        <Spinner class="subscription__spinner" />
        <span>{{ words.waitingForPayment }}</span>
      </p>
      <Button type="button" variant="ghost" size="small" @click="cancel">
        {{ words.stopWaiting }}
      </Button>
    </div>
    <template v-if="!isStart">
      <p v-for="(line, index) in problems" :key="index" role="alert" class="subscription__problem">
        {{ line }}
      </p>
    </template>
  </IslandCard>
</template>
