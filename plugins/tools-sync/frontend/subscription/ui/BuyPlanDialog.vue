<script setup lang="ts">
/**
 * The plans to subscribe to as three tiles, with a Monthly | Yearly switch over them that carries the saving of a
 * year on its Yearly half. A tile shows the size, what fits in it and the price, and a press picks it; the 100 GB
 * tile is picked at the start and, when the dialog buys a plan, marked as recommended. Under the tiles, what every plan includes. Subscribe emits
 * the picked plan. In place of the tiles it says why there are no plans, or that they load. The pick is a model: the
 * card keeps it while the dialog is drawn again, as when the plans load again. Given the id of the current plan, the
 * dialog changes the plan: the tile of the current plan is marked and cannot be picked, and Change plan emits the pick.
 */
import { computed } from 'vue'
import { Check } from '@lucide/vue'
import { Button, Dialog } from '@numen/ui'
import {
  getBilledText,
  getOfferLine,
  getShownOffers,
  hasBothPeriods,
  RECOMMENDED_PICK,
  RECOMMENDED_SIZE,
  type BillingPeriod,
  type PlanOffer,
  type PlanPick,
} from '../lib/subscriptionView'
import { WORDS as words } from '../../words'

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

const pick = defineModel<PlanPick>('pick', { default: () => RECOMMENDED_PICK })

const period = computed<BillingPeriod>({
  get: () => pick.value.period,
  set: (value) => (pick.value = { ...pick.value, period: value }),
})
const pickedSize = computed<string>({
  get: () => pick.value.size,
  set: (value) => (pick.value = { ...pick.value, size: value }),
})
const hasProblem = computed(() => (props.problem ?? '') !== '')
const hasSwitch = computed(() => hasBothPeriods(props.offers))
const shown = computed(() => getShownOffers(props.offers, period.value))
const isCurrent = (offer: PlanOffer): boolean => offer.id === props.currentId
const picked = computed(() =>
  shown.value.find((offer) => offer.size === pickedSize.value && !isCurrent(offer)),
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
    <div class="plan-tiles" role="radiogroup" :aria-label="words.storageRow">
      <button
        v-for="offer in shown"
        :key="offer.id"
        type="button"
        role="radio"
        class="plan-tile"
        :aria-checked="offer.size === pickedSize && !isCurrent(offer)"
        :aria-label="offer.size"
        :disabled="isCurrent(offer)"
        @click="pickedSize = offer.size"
      >
        <span v-if="isCurrent(offer)" class="plan-tile__mark">{{ words.currentPlan }}</span>
        <span
          v-else-if="currentId === undefined && offer.size === RECOMMENDED_SIZE"
          class="plan-tile__mark"
        >
          {{ words.recommended }}
        </span>
        <span class="plan-tile__size">{{ offer.size }}</span>
        <ul class="plan-tile__fits">
          <li v-for="line in words.planFits[offer.size] ?? []" :key="line">{{ line }}</li>
        </ul>
        <span class="plan-tile__cost">
          <span class="plan-tile__price">
            {{ offer.price }}&nbsp;
            <small>{{ words.perMonth }}</small>
          </span>
          <span class="plan-tile__billed">{{ getBilledText(offer) || words.billedMonthly }}</span>
        </span>
      </button>
    </div>
    <div class="plan-included">
      <ul class="plan-included__list">
        <li v-for="item in words.planIncludes" :key="item.title" class="plan-included__item">
          <Check :size="14" class="plan-included__check" aria-hidden="true" />
          <span class="plan-included__body">
            <span class="plan-included__name">{{ item.title }}</span>
            <span class="plan-included__text">{{ item.text }}</span>
          </span>
        </li>
      </ul>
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
  grid-template-columns: repeat(3, 1fr);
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

.plan-tile__size {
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
