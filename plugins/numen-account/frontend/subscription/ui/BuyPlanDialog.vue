<script setup lang="ts">
/**
 * The plans to subscribe to as tiles, with a Monthly | Yearly switch over them that carries the saving of a
 * year on its Yearly half. A tile shows the name, what the plan gives in a month and the price, and a press picks it; the tile
 * the server recommends is picked at the start and, when the dialog buys a plan, marked as recommended. Under the tiles, what every plan includes. Subscribe emits
 * the picked plan. In place of the tiles it says why there are no plans, or that they load. The pick is a model: the
 * card keeps it while the dialog is drawn again, as when the plans load again. Given the id of the current plan, the
 * dialog changes the plan: the tile of the current plan is marked and cannot be picked, and Change plan emits the pick.
 */
import { computed } from 'vue'
import { Button, Dialog } from '@numen/ui'
import {
  getOfferLine,
  getShownOffers,
  hasBothPeriods,
  START_PICK,
  type BillingPeriod,
  type PlanOffer,
  type PlanPick,
} from '../lib/subscriptionView'
import { WORDS as words } from '../../words'
import PlanIncludedList from './PlanIncludedList.vue'
import PlanTile from './PlanTile.vue'

const props = defineProps<{
  offers: readonly PlanOffer[]
  saving: string
  problem?: string | undefined
  currentId?: string | undefined
}>()

const emit = defineEmits<{
  (event: 'choose', offer: PlanOffer): void
  (event: 'cancel'): void
}>()

const pick = defineModel<PlanPick>('pick', { default: () => START_PICK })

const period = computed<BillingPeriod>({
  get: () => pick.value.period,
  set: (value) => (pick.value = { ...pick.value, period: value }),
})
const recommendedName = computed(() =>
  props.currentId === undefined
    ? (props.offers.find((offer) => offer.isRecommended)?.name ?? '')
    : '',
)
const pickedName = computed<string>({
  get: () => pick.value.name || recommendedName.value,
  set: (value) => (pick.value = { ...pick.value, name: value }),
})
const hasProblem = computed(() => (props.problem ?? '') !== '')
const hasSwitch = computed(() => hasBothPeriods(props.offers))
const shown = computed(() => getShownOffers(props.offers, period.value))
const isCurrent = (offer: PlanOffer): boolean => offer.id === props.currentId
const picked = computed(() =>
  shown.value.find((offer) => offer.name === pickedName.value && !isCurrent(offer)),
)

function onBuy(): void {
  if (picked.value !== undefined) emit('choose', picked.value)
}
</script>

<template>
  <Dialog
    :label="words.choosePlanTitle"
    :close-label="words.closeDialog"
    size="xl"
    @cancel="emit('cancel')"
  >
    <div v-if="hasSwitch" class="plan-period" role="radiogroup" :aria-label="words.billingPeriod">
      <button
        type="button"
        role="radio"
        class="plan-period__half"
        :aria-checked="period === 'month'"
        @click="period = 'month'"
      >
        {{ words.monthly }}
      </button>
      <button
        type="button"
        role="radio"
        class="plan-period__half"
        :aria-checked="period === 'year'"
        @click="period = 'year'"
      >
        {{ words.yearly }}
        <span v-if="saving !== ''" class="plan-period__save">{{ saving }}</span>
      </button>
    </div>
    <p v-if="offers.length === 0 && hasProblem" role="alert" class="plan-note">{{ problem }}</p>
    <p v-else-if="offers.length === 0" role="status" class="plan-note">{{ words.plansLoading }}</p>
    <div class="plan-tiles" role="radiogroup" :aria-label="words.planRow">
      <PlanTile
        v-for="offer in shown"
        :key="offer.id"
        :offer="offer"
        :is-picked="offer.name === pickedName && !isCurrent(offer)"
        :is-current="isCurrent(offer)"
        :is-recommended-allowed="currentId === undefined"
        @select="pickedName = offer.name"
      />
    </div>
    <div class="plan-included">
      <PlanIncludedList />
    </div>
    <template #actions>
      <span class="plan-summary">{{ picked === undefined ? '' : getOfferLine(picked) }}</span>
      <Button class="plan-buy" :disabled="picked === undefined" @click="onBuy">
        {{ currentId === undefined ? words.subscribe : words.changePlan }}
      </Button>
    </template>
  </Dialog>
</template>

<style>
.plan-period {
  display: grid;
  grid-template-columns: 1fr 1fr;
  padding: 0.1875rem;
  border: var(--numen-stroke) solid var(--numen-edge);
  border-radius: var(--numen-radius-panel);
  background: var(--numen-field-bg);
}

.plan-period__half {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.5rem;
  block-size: 2rem;
  padding: 0 1rem;
  border: 0;
  border-radius: calc(var(--numen-radius-panel) - 0.1875rem - var(--numen-stroke));
  background: none;
  color: var(--numen-hushed);
  font: inherit;
  font-weight: var(--numen-weight-medium);
  cursor: pointer;
  transition:
    background-color var(--numen-motion-hover),
    color var(--numen-motion-hover);
}

.plan-period__half[aria-checked='true'] {
  background: color-mix(in oklab, var(--numen-raised), var(--numen-ink) 10%);
  color: var(--numen-ink);
  box-shadow: 0 var(--numen-stroke) var(--numen-caret) var(--numen-scrim);
}

.plan-period__half:focus-visible {
  outline: var(--numen-stroke) solid var(--numen-accent);
}

.plan-period__save {
  padding: 0.125rem 0.5rem;
  border: var(--numen-stroke) solid color-mix(in oklab, var(--numen-positive), transparent 60%);
  border-radius: var(--numen-radius-pill);
  background: color-mix(in oklab, var(--numen-positive) 15%, transparent);
  color: var(--numen-positive);
  font-size: var(--numen-text-1);
  font-weight: var(--numen-weight-semibold);
}

.plan-note {
  margin: 0;
  padding-block: var(--numen-inset);
  color: var(--numen-hushed);
}

.plan-tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
  gap: var(--numen-inset-wide);
  padding-block-start: var(--numen-inset);
}

.plan-tile {
  position: relative;
  display: flex;
  flex-direction: column;
  padding: var(--numen-gutter);
  border: var(--numen-stroke) solid var(--numen-edge);
  border-radius: var(--numen-radius-panel);
  background: transparent;
  color: var(--numen-ink);
  font: inherit;
  text-align: start;
  cursor: pointer;
}

.plan-tile:disabled {
  background: color-mix(in oklab, var(--numen-raised), var(--numen-ink) 4%);
  color: var(--numen-hushed);
  cursor: default;
}

.plan-tile:hover:not(:disabled) {
  background: color-mix(in oklab, var(--numen-raised), var(--numen-ink) 4%);
}

.plan-tile:focus-visible {
  outline: var(--numen-stroke) solid var(--numen-accent);
  outline-offset: var(--numen-caret);
}

.plan-tile[aria-checked='true'] {
  border-color: var(--numen-accent);
  background: color-mix(in oklab, var(--numen-raised), var(--numen-accent) 7%);
}

.plan-summary {
  margin-inline-end: auto;
  color: var(--numen-hushed);
}

.plan-tile__mark {
  position: absolute;
  inset-block-start: 0;
  inset-inline-start: 50%;
  padding: 0.125rem 0.5rem;
  border-radius: var(--numen-radius-pill);
  border: var(--numen-stroke) solid var(--numen-edge);
  background: color-mix(in oklab, var(--numen-raised), var(--numen-ink) 10%);
  color: var(--numen-ink);
  font-size: var(--numen-text-1);
  font-weight: var(--numen-weight-semibold);
  white-space: nowrap;
  transform: translate(-50%, -50%);
}

.plan-tile[aria-checked='true'] .plan-tile__mark {
  border-color: color-mix(in oklab, var(--numen-accent), transparent 60%);
  background: color-mix(in oklab, var(--numen-raised), var(--numen-accent) 15%);
  color: var(--numen-accent);
}

.plan-tile__name {
  margin-block-end: var(--numen-inset-wide);
  font-size: var(--numen-text-4);
  font-weight: var(--numen-weight-semibold);
  line-height: var(--numen-line-height-tight);
  letter-spacing: var(--numen-tracking-tight);
}

.plan-tile__fits {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 0.25rem;
  margin: 0;
  padding: 0;
  list-style: none;
  line-height: var(--numen-line-height);
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.plan-tile__cost {
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
  margin-block-start: var(--numen-inset-wide);
  padding-block-start: var(--numen-inset-wide);
  border-block-start: var(--numen-stroke) solid var(--numen-rule);
}

.plan-tile__price {
  font-size: var(--numen-text-3);
  font-weight: var(--numen-weight-semibold);
  font-variant-numeric: tabular-nums;
}

.plan-tile__price small,
.plan-tile__billed {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-regular);
}

.plan-buy {
  min-inline-size: 8rem;
}

.plan-included {
  display: flex;
  flex-direction: column;
  gap: var(--numen-inset);
  margin-block-start: var(--numen-inset);
}

.plan-included__list {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: var(--numen-inset-wide) var(--numen-gutter);
  margin: 0;
  padding: 0;
  list-style: none;
}

.plan-included__item {
  display: flex;
  align-items: flex-start;
  gap: 0.5rem;
}

.plan-included__body {
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
}

.plan-included__name {
  display: block;
  font-weight: var(--numen-weight-medium);
}

.plan-included__text {
  display: block;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.plan-included__check {
  flex: none;
  margin-block-start: 0.1875rem;
  color: var(--numen-hushed);
}
</style>
