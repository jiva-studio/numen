<script setup lang="ts">
/**
 * The plans to choose, a row each with the size and the price for a month, and under the price of a yearly plan
 * the price of its year. Plans sold by the month and by the year get a Monthly | Yearly switch over the rows, with
 * the saving of a year next to it; it starts on the period of the current plan, or on Monthly. The current plan is
 * marked and cannot be chosen. Choosing a plan emits it; nothing is done here.
 */
import { computed, ref } from 'vue'
import { ChevronRight } from '@lucide/vue'
import { SegmentedControl } from '@numen/ui'
import {
  getBilledText,
  getOfferLine,
  getShownOffers,
  getStartPeriod,
  hasBothPeriods,
  type PlanOffer,
} from '../lib/subscriptionView'
import { WORDS as words } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{ offers: readonly PlanOffer[]; saving: string; currentId?: string }>(),
  { currentId: '' },
)
const emit = defineEmits<{ (event: 'choose', offer: PlanOffer): void }>()

/* --------------------------------- State ---------------------------------- */
const PERIODS = [
  { id: 'month', text: words.monthly },
  { id: 'year', text: words.yearly },
]
const period = ref<string>(getStartPeriod(props.offers, props.currentId))
const hasSwitch = computed(() => hasBothPeriods(props.offers))
const shown = computed(() => getShownOffers(props.offers, period.value))
</script>

<template>
  <div class="subscription__plans">
    <div v-if="hasSwitch" class="subscription__period">
      <SegmentedControl v-model="period" :choices="PERIODS" :aria-label="words.billingPeriod" />
      <span v-if="saving !== ''" class="subscription__save">{{ saving }}</span>
    </div>
    <button
      v-for="offer in shown"
      :key="offer.id"
      type="button"
      class="subscription__row subscription__offer"
      :disabled="offer.id === currentId"
      :aria-label="offer.id === currentId ? undefined : words.choosePlan(getOfferLine(offer))"
      @click="emit('choose', offer)"
    >
      <span class="subscription__label">
        <span class="subscription__name">
          {{ offer.size }}
          <span v-if="offer.id === currentId" class="subscription__current-tag">
            {{ words.currentPlan }}
          </span>
        </span>
      </span>
      <span class="subscription__value">
        <span v-if="offer.price !== ''" class="subscription__cost">
          <span class="subscription__price">
            {{ offer.price }}
            <small>{{ words.perMonth }}</small>
          </span>
          <small v-if="getBilledText(offer) !== ''" class="subscription__billed">
            {{ getBilledText(offer) }}
          </small>
        </span>
        <ChevronRight
          class="subscription__chevron"
          :class="{ 'subscription__chevron--hidden': offer.id === currentId }"
          :size="16"
          aria-hidden="true"
        />
      </span>
    </button>
  </div>
</template>
