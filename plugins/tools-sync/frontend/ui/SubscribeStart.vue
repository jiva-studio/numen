<script setup lang="ts">
/**
 * What the Numen Sync card shows with no subscription: in the middle an icon, what the plugin does, and two links,
 * "Choose a plan" and "I have a key", that open the dialog of the plans and the dialog of the license key. The
 * dialogs go with this view: once a subscription starts the card drops the view and both dialogs close.
 */
import { ref } from 'vue'
import { CloudSync } from '@lucide/vue'
import type { PlanOffer } from '../lib/subscriptionView'
import { WORDS as words } from '../words'
import BuyPlanDialog from './BuyPlanDialog.vue'
import LinkKeyDialog from './LinkKeyDialog.vue'

defineProps<{
  canChoosePlan: boolean
  canLinkKey: boolean
  offers: readonly PlanOffer[]
  saving: string
  keyProblem: string
  isLinking: boolean
}>()

const typedKey = defineModel<string>('typedKey', { required: true })

const emit = defineEmits<{
  (event: 'buy', offer: PlanOffer): void
  (event: 'link-key'): void
  (event: 'open-docs'): void
}>()

const isChoosingPlan = ref(false)
const isLinkingKey = ref(false)

function onBuy(offer: PlanOffer): void {
  isChoosingPlan.value = false
  emit('buy', offer)
}
</script>

<template>
  <div class="sync-start">
    <span class="sync-start__badge" aria-hidden="true">
      <CloudSync :size="28" :stroke-width="1.75" />
    </span>
    <h3 class="sync-start__title">{{ words.startTitle }}</h3>
    <p class="sync-start__text">{{ words.startText }}</p>
    <div class="sync-start__links">
      <button
        v-if="canChoosePlan"
        type="button"
        class="sync-start__link"
        @click="isChoosingPlan = true"
      >
        {{ words.choosePlanTitle }}
      </button>
      <span v-if="canChoosePlan && canLinkKey" class="sync-start__dot" aria-hidden="true">·</span>
      <button v-if="canLinkKey" type="button" class="sync-start__link" @click="isLinkingKey = true">
        {{ words.haveKey }}
      </button>
    </div>
    <BuyPlanDialog
      v-if="isChoosingPlan && canChoosePlan"
      :offers="offers"
      :saving="saving"
      @choose="onBuy"
      @cancel="isChoosingPlan = false"
    />
    <LinkKeyDialog
      v-if="isLinkingKey && canLinkKey"
      v-model="typedKey"
      :problem="keyProblem"
      :is-linking="isLinking"
      @link="emit('link-key')"
      @open-docs="emit('open-docs')"
      @cancel="isLinkingKey = false"
    />
  </div>
</template>

<style>
.sync-start {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--numen-inset);
  padding-block: calc(3 * var(--numen-inset));
  text-align: center;
}

.sync-start__badge {
  display: grid;
  place-items: center;
  inline-size: 3.5rem;
  block-size: 3.5rem;
  border-radius: var(--numen-radius-panel);
  background-color: color-mix(in oklab, var(--numen-accent), transparent 84%);
  color: var(--numen-accent);
  transform: rotate(-6deg);
}

.sync-start__title {
  margin: var(--numen-inset) 0 0;
  font-size: var(--numen-font-size);
  font-weight: 600;
}

.sync-start__text {
  margin: 0;
  max-inline-size: 26rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  line-height: var(--numen-line-height);
}

.sync-start__links {
  display: flex;
  align-items: center;
  gap: var(--numen-inset);
  margin-block-start: var(--numen-inset);
}

.sync-start__link {
  padding: 0;
  border: 0;
  background: none;
  color: var(--numen-accent);
  font: inherit;
  font-weight: 500;
  cursor: pointer;
}

.sync-start__link:hover,
.sync-start__link:focus-visible {
  outline: none;
  text-decoration: underline;
  text-underline-offset: 0.2em;
}

.sync-start__dot {
  color: var(--numen-hushed);
}
</style>
