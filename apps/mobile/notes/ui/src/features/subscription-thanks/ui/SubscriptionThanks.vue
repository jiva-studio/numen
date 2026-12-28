<script setup lang="ts">
/**
 * The whole screen that thanks for a bought subscription: the mark of Numen with what the plan gives around it, the plan
 * and the date it renews, empty when it is not known, and one button that emits `close`. Confetti bursts from the mark
 * once.
 */
import { FloatingButton } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import type { ConfettiFlight } from '../lib/confetti'
import type { BoughtPlan } from '../lib/planNotes'
import ConfettiLayer from './ConfettiLayer.vue'
import PlanPlex from './PlanPlex.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ plan: BoughtPlan; date: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: [] }>()

/* --------------------------------- State ---------------------------------- */
const FLIGHT: ConfettiFlight = { x: 0.5, y: 0.38, spread: 150, speed: 1250 }
const SEED = 7
</script>

<template>
  <section class="numen subscription-thanks" data-testid="subscription-thanks">
    <div class="subscription-thanks__content">
      <PlanPlex :plan="plan" />
      <h1 class="subscription-thanks__title">{{ t('thanks.title') }}</h1>
      <p class="subscription-thanks__line">{{ t('thanks.planLine', { name: plan.name }) }}</p>
      <p v-if="date" class="subscription-thanks__line subscription-thanks__line--quiet">
        {{ t('thanks.renewsOn', { date }) }}
      </p>
    </div>
    <FloatingButton
      class="subscription-thanks__button"
      tone="accent"
      :text="t('common.done')"
      @click="emit('close')"
    />
    <ConfettiLayer :flight="FLIGHT" :seed="SEED" />
  </section>
</template>

<style scoped>
.subscription-thanks {
  position: relative;
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  block-size: 100%;
  overflow: hidden;
  padding: max(1.5rem, env(safe-area-inset-top)) 1.25rem var(--numen-float-bottom);
  background: var(--numen-surface);
  color: var(--numen-ink);
  font-family: var(--numen-font-sans);
  font-size: var(--numen-phone-text);
  text-align: center;
}

.subscription-thanks__content {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-block-size: 0;
  overflow-y: auto;
  scrollbar-width: none;
}

/* Centred while it fits, and read from its top when it does not. */
.subscription-thanks__content > :first-child {
  margin-block-start: auto;
}

.subscription-thanks__content > :last-child {
  margin-block-end: auto;
}

.subscription-thanks__title {
  margin: 0 0 0.5rem;
  font-size: var(--numen-phone-title);
  font-weight: var(--numen-weight-bold);
  letter-spacing: var(--numen-tracking-tighter);
  line-height: var(--numen-line-height-snug);
}

.subscription-thanks__line {
  margin: 0;
  line-height: var(--numen-line-height-relaxed);
}

.subscription-thanks__line--quiet {
  color: var(--numen-hushed);
}

.subscription-thanks__button {
  flex: none;
  justify-content: center;
  inline-size: 100%;
  margin-block-start: 1rem;
}
</style>
