<script setup lang="ts">
/** The two steps of linking a device, in one fixed list through every phase: done ones checked, the awaited one active. */
import { computed } from 'vue'
import { StageList, type Stage } from '@numen/ui'
import type { LinkView } from '../../lib/phases'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ view: LinkView }>()

/* --------------------------------- State ---------------------------------- */
const STEPS = ['link.stepScan', 'link.stepApprove'] as const
const ACTIVE_STEP: Partial<Record<LinkView, number>> = { qr: 0, peer: 1, linking: 1 }

const stages = computed<Stage[]>(() => {
  const active = ACTIVE_STEP[props.view] ?? (props.view === 'linked' ? STEPS.length : -1)
  return STEPS.map((key, at) => ({
    id: `step-${at}`,
    label: t(key),
    state: at < active ? 'done' : at === active ? 'active' : 'pending',
  }))
})
</script>

<template>
  <StageList :stages="stages" />
</template>
