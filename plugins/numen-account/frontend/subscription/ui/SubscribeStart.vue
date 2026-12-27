<script setup lang="ts">
/**
 * What the Numen Sync card shows with no subscription: in the middle an icon, what the plugin does, and two links,
 * "Choose a plan" and "I have a key", that open the dialog of the plans and the dialog of the license key. The
 * dialogs go with this view: once a subscription starts the card drops the view and both dialogs close. Choose a plan
 * emits open-plans, so the card can ask for plans it does not know yet; the dialog shows them as they load. The plan
 * picked in it is a model, so the card keeps it while this view is drawn again.
 */
import { ref } from 'vue'
import { CloudSync } from '@lucide/vue'
import { EmptyBlock } from '@numen/ui'
import { START_PICK, type PlanOffer, type PlanPick } from '../lib/subscriptionView'
import { WORDS as words } from '../../words'
import BuyPlanDialog from './BuyPlanDialog.vue'
import LinkKeyDialog from './LinkKeyDialog.vue'
import type { SubscribeStartProps } from './SubscribeStart.types'

defineProps<SubscribeStartProps>()

const typedKey = defineModel<string>('typedKey', { required: true })
const isChoosingPlan = defineModel<boolean>('isChoosingPlan', { default: false })
const pick = defineModel<PlanPick>('pick', { default: () => START_PICK })

const emit = defineEmits<{
  (event: 'buy', offer: PlanOffer): void
  (event: 'link-key'): void
  (event: 'open-page', url: string): void
  (event: 'open-plans'): void
}>()

const isLinkingKey = ref(false)

function onOpenPlans(): void {
  pick.value = START_PICK
  isChoosingPlan.value = true
  emit('open-plans')
}

function onBuy(offer: PlanOffer): void {
  isChoosingPlan.value = false
  emit('buy', offer)
}
</script>

<template>
  <EmptyBlock :icon="CloudSync" :title="words.startTitle" :text="words.startText">
    <div class="sync-start">
      <div class="sync-start__links">
        <button v-if="canChoosePlan" type="button" class="sync-start__link" @click="onOpenPlans">
          {{ words.choosePlanTitle }}
        </button>
        <span v-if="canChoosePlan && canLinkKey" class="sync-start__dot" aria-hidden="true">·</span>
        <button
          v-if="canLinkKey && saving === 'never'"
          type="button"
          class="sync-start__link"
          @click="isLinkingKey = true"
        >
          {{ words.haveKey }}
        </button>
      </div>
      <p
        v-for="(line, index) in problems"
        :key="index"
        role="alert"
        class="caution caution--card sync-start__problem"
      >
        {{ line }}
      </p>
    </div>
    <BuyPlanDialog
      v-if="isChoosingPlan"
      v-model:pick="pick"
      :offers="offers"
      :saving="saving"
      :problem="plansProblem"
      @choose="onBuy"
      @cancel="isChoosingPlan = false"
    />
    <LinkKeyDialog
      v-if="isLinkingKey && canLinkKey"
      v-model="typedKey"
      :problem="keyProblem"
      :is-linking="isLinking"
      @link="emit('link-key')"
      @open-page="emit('open-page', $event)"
      @cancel="isLinkingKey = false"
    />
  </EmptyBlock>
</template>

<style>
.sync-start {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--numen-inset);
}

.sync-start__problem {
  max-inline-size: calc(48 * var(--numen-inset));
}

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
  font-weight: var(--numen-weight-medium);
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
