<script setup lang="ts">
/**
 * The page of the subscription. Without one, or after it expired: what Numen Sync gives and the plans to buy. With one:
 * its plan, the date it renews or ends and the space used; then changing the plan (a page), or renewing a cancelled
 * one, and managing it on the page of the payment provider, where the payment method is updated and the subscription
 * is cancelled. Always: the terms and the privacy policy of Numen Sync, opened in the browser.
 */
import { computed } from 'vue'
import { PageNote, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import type { SubscriptionState } from '../../model/useSubscription'
import { WORDS } from '../../words'
import SubscriptionPlans from './SubscriptionPlans.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ sub: SubscriptionState }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [page: string]; link: [url: string] }>()

/* --------------------------------- State ---------------------------------- */
const current = computed(() => props.sub.state.subscription.value)
const isBuying = computed(() => !current.value || current.value.state === 'expired')
const planName = computed(() => {
  const plan = props.sub.plan.value
  return plan ? WORDS.planName(plan.size, plan.isYearly) : ''
})
</script>

<template>
  <template v-if="isBuying">
    <PageNote>{{ WORDS.noSubscriptionText }}</PageNote>
    <SubscriptionPlans :sub="sub" />
  </template>

  <template v-else-if="current">
    <SettingsGroup :title="WORDS.currentPlan">
      <ValueRow :title="WORDS.plan" :value="planName" is-static />
      <ValueRow
        :title="current.state === 'cancelled' ? WORDS.ends : WORDS.renews"
        :detail="current.state === 'cancelled' ? WORDS.wontRenew : ''"
        :value="current.date"
        is-static
      />
      <ValueRow :title="WORDS.storage" :detail="WORDS.storageDetail" :value="current.storage" is-static />
    </SettingsGroup>
    <SettingsGroup>
      <ValueRow v-if="current.canResume" :title="WORDS.renewPlan(planName)" @open="sub.renew" />
      <ValueRow
        v-else-if="current.canChangePlan"
        :title="WORDS.changePlan"
        is-page
        @open="emit('open', 'plans')"
      />
      <ValueRow
        :title="current.state === 'paymentFailed' ? WORDS.updatePaymentMethod : WORDS.manageSubscription"
        :detail="WORDS.manageDetail"
        @open="sub.manage"
      />
    </SettingsGroup>
  </template>

  <PageNote v-if="sub.state.problem.value" tone="alarm" role="alert">{{ sub.state.problem.value }}</PageNote>
  <SettingsGroup>
    <ValueRow :title="WORDS.termsOfUse" @open="emit('link', WORDS.termsLink)" />
    <ValueRow :title="WORDS.privacyPolicy" @open="emit('link', WORDS.privacyLink)" />
  </SettingsGroup>
</template>
