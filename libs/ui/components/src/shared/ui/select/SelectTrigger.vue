<script setup lang="ts">
/**
 * The line a select shows at rest: what is in force on one line, and the mark that it opens.
 * Attributes and listeners fall through to the button.
 */
import { useTemplateRef } from 'vue'
import { ChevronDown } from '@lucide/vue'
import { joinClasses } from '@/shared/lib/dom/classes'
import { Tooltip, useTooltip } from '../tooltip'
import type { SelectTriggerProps } from './SelectTrigger.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<SelectTriggerProps>()

defineExpose({
  /** The button itself. */
  get element() {
    return element.value
  },
})

/* ---------------------------------- State --------------------------------- */
const element = useTemplateRef<HTMLButtonElement>('element')
const problemTip = useTooltip()
</script>

<template>
  <button
    ref="element"
    type="button"
    data-slot="select"
    :aria-haspopup="hasPopup"
    :aria-expanded="isExpanded"
    :disabled="isDisabled"
    :aria-description="problem || undefined"
    :aria-invalid="problem ? true : undefined"
    :class="
      joinClasses(
        'flex w-full max-w-full min-w-0 items-center justify-between gap-2',
        'h-action rounded-node border-field-rule bg-field border px-2.5',
        'text-ink text-left font-sans text-base leading-none',
        'ease-numen cursor-pointer transition-colors duration-100 outline-none',
        'hover:border-rule',
        problem && 'border-alarm hover:border-alarm',
        'focus-visible:outline-none',
        'disabled:cursor-not-allowed disabled:opacity-50',
        props.class,
      )
    "
    @mouseenter="problemTip.open($event, problem ?? '')"
    @mouseleave="problemTip.close"
    @focus="problemTip.open($event, problem ?? '')"
    @blur="problemTip.close"
  >
    <span class="select__reading min-w-0" :class="{ 'text-hushed': isHushed }">
      {{ text }}
    </span>
    <ChevronDown class="select__mark shrink-0" aria-hidden="true" />
    <Teleport to="body">
      <Tooltip v-if="problemTip.at.value && problem" :id="problemTip.id" :at="problemTip.at.value">
        {{ problem }}
      </Tooltip>
    </Teleport>
  </button>
</template>

<style scoped>
/* One line, then an ellipsis. A model is named by a word and addressed by a
   line too long to read, and the name is what the line carries. */
.select__reading {
  --lead: 0.125rem;

  padding-block: var(--lead);
  line-height: var(--numen-line-height);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* Lucide draws on a 24 grid, and the stroke is given in those units. */
.select__mark {
  --mark: 0.875rem;

  inline-size: var(--mark);
  block-size: var(--mark);
  stroke-width: 1.875;
  color: var(--numen-hushed);
}
</style>
