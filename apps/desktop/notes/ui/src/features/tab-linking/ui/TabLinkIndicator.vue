<script setup lang="ts">
/**
 * Visual indicator for a linked tab, displaying the link icon and group color badge.
 */
import { computed } from 'vue'
import { Link2 } from '@lucide/vue'
import { Tooltip, useTooltip } from '@numen/ui'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{
    isLinked?: boolean
    colorIndex?: number | undefined
  }>(),
  { isLinked: false, colorIndex: 1 },
)

/* --------------------------------- State ---------------------------------- */
const tip = useTooltip()
const LINK_COLORS: Readonly<Partial<Record<number, string>>> = {
  1: 'var(--numen-blue, #3b82f6)',
  2: 'var(--numen-leaf, #22c55e)',
  3: 'var(--numen-amber, #f59e0b)',
  4: 'var(--numen-purple, #a855f7)',
}

const linkColor = computed(() => LINK_COLORS[props.colorIndex] ?? 'var(--numen-blue, #3b82f6)')

const iconStyle = computed(() => ({
  color: linkColor.value,
}))
</script>

<template>
  <span
    v-if="props.isLinked"
    class="tab-link-indicator"
    :aria-label="t('tabs.linked')"
    :aria-describedby="tip.describedBy.value"
    @mouseenter="tip.open"
    @mouseleave="tip.close"
  >
    <Link2 class="tab-link-indicator__icon" :style="iconStyle" aria-hidden="true" />
  </span>
  <Teleport to="body">
    <Tooltip v-if="tip.at.value && props.isLinked" :id="tip.id" :at="tip.at.value">
      {{ t('tabs.linked') }}
    </Tooltip>
  </Teleport>
</template>

<style scoped>
.tab-link-indicator {
  --pad-start: 0.125rem;
  display: inline-flex;
  align-items: center;
  padding-inline-start: var(--pad-start);
  user-select: none;
  -webkit-user-select: none;
}

.tab-link-indicator__icon {
  --size: 0.85rem;
  inline-size: var(--size);
  block-size: var(--size);
  stroke-width: 2.25;
}
</style>
