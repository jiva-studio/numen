<script setup lang="ts">
/**
 * Every sheet of a phone screen: it rises from the bottom with a card, then, apart under it, the Cancel button.
 *
 * The first card holds, in order, the title, a quieter line, what the default slot draws (a preview, a field), and the
 * items full width, one under another. Given `current`, the items are options, each with its own quieter line where it
 * has one, and the current one is marked with a ground and a check. Otherwise they are actions, the one that removes
 * something in the alarm colour.
 *
 * The foot actions of a sheet sit between the card and its lower buttons. A sheet that
 * confirms one thing, an input or a choice (`doneLabel`) has the confirming button under the card and Cancel under
 * it, one under the other, full width and shaped alike, the confirming one in the accent or, when it removes something
 * (`doneTone`), the alarm colour. No label wraps. An options list without a preview applies a tap and closes, with
 * Cancel alone under it. A tap on an item passes it on and closes the sheet, unless the sheet confirms: then it stays
 * open so a preview can follow the choice, the confirming button emits `done` and closes it, and Cancel tells the caller to put
 * back what it had. Cancel, Escape or a tap outside closes the sheet with `cancel`.
 *
 * `isMenu` makes it the menu the floating bar opens: one card rising from the bar, the title for a screen reader only,
 * the items with the lead the `lead` slot draws, the foot actions inside the card (emitted as `foot`), then
 * what the `foot-end` slot draws, and no Cancel.
 */
import { computed, type FunctionalComponent } from 'vue'
import { DialogContent, DialogOverlay, DialogRoot } from 'reka-ui'
import type { ActionSheetProps, ActionSheetSlots, SheetLead } from './ActionSheet.types'
import SheetFoot from './SheetFoot.vue'
import SheetHead from './SheetHead.vue'
import SheetItems from './SheetItems.vue'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<ActionSheetProps>(), {
  cancelLabel: '',
  detail: '',
  current: null,
  doneLabel: '',
  doneTone: undefined,
  isMenu: false,
  currentLabel: '',
  awayLabel: '',
  footActions: () => [],
})

const isOpen = defineModel<boolean>('open', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ act: [id: string]; foot: [id: string]; done: []; cancel: [] }>()

const slots = defineSlots<ActionSheetSlots>()

/* --------------------------------- State ---------------------------------- */
const lead = computed<SheetLead | undefined>(() =>
  slots.lead ? (leadProps) => slots.lead?.(leadProps) ?? [] : undefined,
)
const footEnd = computed<FunctionalComponent | undefined>(() =>
  slots['foot-end'] ? () => slots['foot-end']?.() ?? [] : undefined,
)

/* -------------------------------- Handlers -------------------------------- */
function onAct(id: string): void {
  emit('act', id)
  if (!props.doneLabel) isOpen.value = false
}

function onFoot(id: string): void {
  emit('foot', id)
  isOpen.value = false
}

function onDone(): void {
  emit('done')
  isOpen.value = false
}

function onOpenChange(open: boolean): void {
  if (!open) onCancel()
}

function onCancel(): void {
  emit('cancel')
  isOpen.value = false
}
</script>

<template>
  <DialogRoot :open="isOpen" @update:open="onOpenChange">
    <DialogOverlay class="numen action-sheet__dim" />
    <DialogContent
      class="numen action-sheet rise-numen"
      :class="{ 'action-sheet--menu': isMenu, 'card-numen': isMenu }"
      :aria-describedby="undefined"
    >
      <div
        class="action-sheet__card"
        :class="{ 'card-numen': !isMenu, 'action-sheet__card--options': current !== null }"
      >
        <SheetHead :title="title" :detail="detail" :is-hidden="isMenu" />
        <slot />
        <SheetItems
          :items="items"
          :current="current"
          :current-label="currentLabel"
          :away-label="awayLabel"
          :lead="lead"
          @act="onAct"
        />
      </div>
      <SheetFoot
        v-if="footActions.length > 0"
        :actions="footActions"
        :end="footEnd"
        :class="{ 'action-sheet__actions': !isMenu }"
        @act="onFoot"
      />
      <button
        v-if="doneLabel"
        type="button"
        class="sheet-button-numen card-numen action-sheet__cancel action-sheet__done"
        :class="{ 'action-sheet__done--alarm': doneTone === 'alarm' }"
        @click="onDone"
      >
        {{ doneLabel }}
      </button>
      <button
        v-if="cancelLabel"
        type="button"
        class="sheet-button-numen card-numen action-sheet__cancel"
        @click="onCancel"
      >
        {{ cancelLabel }}
      </button>
    </DialogContent>
  </DialogRoot>
</template>

<style scoped>
.action-sheet__dim {
  position: absolute;
  z-index: var(--numen-lift-sheet);
  inset: 0;
  background: var(--numen-scrim);
}

.action-sheet {
  position: absolute;
  z-index: var(--numen-lift-sheet);
  inset-inline: 0.75rem;
  inset-block-end: var(--numen-float-bottom);
  box-sizing: border-box;
  max-block-size: calc(100% - var(--numen-float-bottom) - 1rem);
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  color: var(--numen-ink);
  font-size: var(--numen-phone-text);
}

/* The menu of the floating bar rises from the bar, one card with nothing under it. */
.action-sheet--menu {
  gap: 0;
  padding: var(--numen-sheet-inset);
  box-shadow: var(--numen-panel-shadow);
  inset-block-end: var(--numen-float-above);
  max-block-size: calc(100% - var(--numen-float-above) - 1rem);
  transform-origin: 8% 100%;
}

.action-sheet--menu .action-sheet__card {
  gap: 0;
  padding: 0;
}

.action-sheet__actions {
  flex: none;
  padding-block-start: 0;
}

.action-sheet__actions :deep(.sheet-foot__button) {
  min-block-size: 3.5rem;
  border: 1px solid var(--numen-rule);
  border-radius: var(--numen-radius-sheet);
  background: var(--numen-raised);
}

.action-sheet:focus-visible {
  outline: none;
}

/* The parts of the sheet are one group over the dimmed screen: none of them shades another. */
.action-sheet__card,
.action-sheet__cancel {
  box-shadow: none;
}

/* A card taller than the screen scrolls; the buttons under it stay. */
.action-sheet__card {
  display: flex;
  flex-direction: column;
  min-block-size: 0;
  overflow-y: auto;
  gap: var(--numen-sheet-inset);
  padding: 1rem var(--numen-sheet-inset) var(--numen-sheet-inset);
}

/* Options are set close, as rows of a list. */
.action-sheet__card--options {
  gap: 0.25rem;
}

.sheet-button-numen {
  background: var(--numen-phone-sheet-button);
}

/* Cancel has the surface of the card and the ink colour, with no tint of its own. */
.action-sheet__cancel {
  flex: none;
  min-block-size: 3.5rem;
  background: var(--numen-raised);
  color: var(--numen-ink);
  font-weight: var(--numen-weight-semibold);
  white-space: nowrap;
}

.action-sheet__done {
  background: var(--numen-accent);
  color: var(--numen-accent-ink);
}

.action-sheet__done--alarm {
  background: var(--numen-alarm);
  color: var(--numen-surface);
}

.action-sheet__cancel:active {
  background-image: var(--numen-press-layer);
}
</style>
