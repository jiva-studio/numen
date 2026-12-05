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
import EmptyBlock from './EmptyBlock.vue'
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
  <EmptyBlock :icon="CloudSync" :title="words.startTitle" :text="words.startText">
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
  </EmptyBlock>
</template>

<style>
.sync-start__links {
  display: flex;
  align-items: center;
  gap: var(--numen-inset);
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
