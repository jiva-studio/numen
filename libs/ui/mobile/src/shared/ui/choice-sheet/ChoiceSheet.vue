<script setup lang="ts">
/**
 * A sheet that rises above the floating bar of a phone and offers a choice:
 * sections of avatars with names (headed only when there is more than one), the current one marked, and an action at
 * the end of the list (make a new one). The `head` slot, given `close`, sits above the sections, split from them by
 * a rule; the `end` slot, given `close`, sits after them, before the action. It is a modal dialog: the screen under it is
 * dimmed and out of reach, focus moves into it, and Escape, a tap on the dim
 * or a choice closes it and gives focus back.
 */
import { Plus } from '@lucide/vue'
import { DialogContent, DialogOverlay, DialogRoot, DialogTitle } from 'reka-ui'
import type { SheetSection } from './ChoiceSheet.types'
import SheetChoiceRow from './SheetChoiceRow.vue'

withDefaults(
  defineProps<{
    title: string
    sections: readonly SheetSection[]
    actionLabel?: string
    currentLabel: string
    awayLabel: string
  }>(),
  { actionLabel: '' },
)

const isOpen = defineModel<boolean>('open', { default: false })

const emit = defineEmits<{ choose: [id: string]; act: [] }>()

defineSlots<{
  head?: (props: { close: () => void }) => unknown
  end?: (props: { close: () => void }) => unknown
}>()

function onClose(): void {
  isOpen.value = false
}

function onChoose(id: string): void {
  emit('choose', id)
  isOpen.value = false
}

function onAct(): void {
  emit('act')
  isOpen.value = false
}
</script>

<template>
  <DialogRoot v-model:open="isOpen">
    <DialogOverlay class="numen choice-sheet__dim" />
    <DialogContent class="numen choice-sheet card-numen rise-numen" :aria-describedby="undefined">
      <DialogTitle class="choice-sheet__title">{{ title }}</DialogTitle>
      <template v-if="$slots.head">
        <slot name="head" :close="onClose" />
        <div class="choice-sheet__rule" />
      </template>
      <section
        v-for="section in sections"
        :key="section.id"
        class="choice-sheet__section"
        :aria-label="section.title"
      >
        <h2 v-if="sections.length > 1" class="choice-sheet__heading">{{ section.title }}</h2>
        <SheetChoiceRow
          v-for="choice in section.choices"
          :key="choice.id"
          :choice="choice"
          :current-label="currentLabel"
          :away-label="awayLabel"
          @choose="onChoose"
        />
      </section>
      <slot name="end" :close="onClose" />
      <button v-if="actionLabel" type="button" class="choice-sheet__act" @click="onAct">
        <span class="choice-sheet__lead"><Plus :size="20" aria-hidden="true" /></span>
        {{ actionLabel }}
      </button>
    </DialogContent>
  </DialogRoot>
</template>

<style scoped>
.choice-sheet__dim {
  position: absolute;
  z-index: var(--numen-lift-sheet);
  inset: 0;
  background: var(--numen-scrim);
}

.choice-sheet {
  position: absolute;
  z-index: var(--numen-lift-sheet);
  inset-inline: 0.75rem;
  inset-block-end: var(--numen-float-above);
  box-sizing: border-box;
  max-block-size: calc(100% - var(--numen-float-above) - 1rem);
  overflow-y: auto;
  padding: var(--numen-sheet-inset);
  color: var(--numen-ink);
  font-size: var(--numen-phone-text);
  transform-origin: 8% 100%;
}

.choice-sheet:focus-visible {
  outline: none;
}

.choice-sheet__title {
  position: absolute;
  inline-size: 0.0625rem;
  block-size: 0.0625rem;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

.choice-sheet__section + .choice-sheet__section .choice-sheet__heading {
  padding-block-start: 0.875rem;
}

.choice-sheet__heading {
  margin: 0;
  padding: 0.625rem 0.75rem 0.375rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-regular);
  letter-spacing: var(--numen-caps-tracking);
  text-transform: uppercase;
}

.choice-sheet__rule {
  margin: 0.5rem 0.75rem;
  border-block-start: 1px solid var(--numen-rule);
}

.choice-sheet__act {
  display: flex;
  gap: 0.75rem;
  align-items: center;
  box-sizing: border-box;
  inline-size: 100%;
  min-block-size: var(--numen-sheet-row);
  padding: 0.5rem 0.75rem;
  border: 0;
  border-radius: var(--numen-radius-sheet-row);
  background: transparent;
  color: var(--numen-ink);
  font: inherit;
  font-weight: var(--numen-weight-semibold);
  text-align: start;
  cursor: pointer;
}

.choice-sheet__act:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}

.choice-sheet__lead {
  display: grid;
  flex: none;
  place-items: center;
  inline-size: var(--numen-sheet-lead);
}
</style>
