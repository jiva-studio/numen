<script lang="ts">
export type PopoverTone = 'neutral' | 'accent' | 'alarm'
</script>

<script setup lang="ts">
/**
 * A chip of a bar that opens a panel under it: the button with its tooltip, and the panel in the top
 * layer under the right edge of the chip, where nothing of the page paints over it.
 *
 * The panel closes on a press outside it and on Escape, and follows the chip when the window is
 * resized. The slot receives `close` for what closes it from inside. The attributes of the component
 * land on the element that holds the chip and the panel.
 */
import { onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { Tooltip, useTooltip } from '../tooltip'
import { isPageMove, useMenuDismissal } from '../menu/interaction/menuDismissal'
import { usePopoverPlacement } from './usePopoverPlacement'

defineOptions({ inheritAttrs: false })

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{
    title: string
    label?: string
    tone?: PopoverTone
    hasPanel?: boolean
    triggerClass?: string
  }>(),
  { label: '', tone: 'neutral', hasPanel: true, triggerClass: '' },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'open'): void
  (event: 'close'): void
}>()

defineSlots<{
  trigger(): unknown
  default(props: { close: () => void }): unknown
}>()

/* --------------------------------- State ---------------------------------- */
const isOpen = ref(false)
const tip = useTooltip()
const root = useTemplateRef<HTMLElement>('root')
const panel = useTemplateRef<HTMLElement>('panel')
const dismissal = useMenuDismissal(root, close, isPageMove)
const { style } = usePopoverPlacement(isOpen, root, panel)

/* --------------------------------- Hooks ---------------------------------- */
watch(isOpen, (open) => {
  if (!open) {
    dismissal.release()
    emit('close')
    return
  }
  dismissal.listen()
  emit('open')
})

watch(
  () => props.hasPanel,
  (has) => {
    if (!has) close()
  },
)

onBeforeUnmount(() => {
  if (isOpen.value) emit('close')
})

/* -------------------------------- Handlers -------------------------------- */
function onToggle(): void {
  if (!props.hasPanel) return
  isOpen.value = !isOpen.value
}

function onEnter(event: Event): void {
  if (props.label) tip.open(event, props.label)
}

function close(): void {
  isOpen.value = false
}
</script>

<template>
  <div ref="root" class="popover" v-bind="$attrs">
    <button
      type="button"
      tabindex="-1"
      class="popover__trigger"
      :class="triggerClass"
      :data-tone="tone"
      :aria-expanded="isOpen"
      aria-haspopup="dialog"
      :aria-label="label || undefined"
      :aria-describedby="tip.describedBy.value"
      @mouseenter="onEnter"
      @mouseleave="tip.close"
      @click="onToggle"
    >
      <slot name="trigger" />
    </button>
    <Teleport to="body">
      <Tooltip v-if="tip.at.value && !isOpen" :id="tip.id" :at="tip.at.value">
        {{ label }}
      </Tooltip>
    </Teleport>

    <div
      v-if="isOpen"
      ref="panel"
      popover="manual"
      class="popover__panel"
      :style="style"
      role="dialog"
      aria-modal="false"
      :aria-label="title"
    >
      <slot :close="close" />
    </div>
  </div>
</template>

<style scoped>
.popover {
  --popover-offset: calc(0.25 * var(--numen-chrome-unit));
  position: relative;
  display: inline-flex;
  align-items: center;
  height: 100%;
  padding-inline: calc(var(--numen-chrome-inset) / 4);
  color: var(--numen-ink);
  user-select: none;
}

/* The chip is flat, with a ground and no border. Height, text size and padding are the same in every
   chip of a bar; only the width follows the content. */
.popover__trigger {
  --chip-height: calc(1.25 * var(--numen-chrome-unit));
  --chip-text: var(--numen-chrome-text-2);
  --chip-pad: calc(0.5 * var(--numen-chrome-unit));
  --chip-mark: calc(0.75 * var(--numen-chrome-unit));
  display: inline-flex;
  align-items: center;
  gap: calc(var(--chip-pad) / 2);
  box-sizing: border-box;
  height: var(--chip-height);
  padding: 0 var(--chip-pad);
  background: var(--numen-surface);
  border: none;
  border-radius: var(--numen-chrome-radius);
  outline: none;
  color: var(--numen-ink);
  font: inherit;
  font-size: var(--chip-text);
  font-variant-numeric: tabular-nums;
  line-height: 1;
  cursor: pointer;
}

/* WebKit sends no click when the node under a press is replaced before the release, and the text of
   a chip is replaced whenever its figure changes. The button itself takes the press. */
.popover__trigger :slotted(*) {
  pointer-events: none;
}

.popover__trigger:hover,
.popover__trigger[aria-expanded='true'] {
  background: color-mix(in oklab, var(--numen-surface), var(--numen-ink) 10%);
}

.popover__trigger[data-tone='accent'],
.popover__trigger[data-tone='accent']:hover,
.popover__trigger[data-tone='accent'][aria-expanded='true'] {
  background: var(--numen-accent);
  color: var(--numen-accent-ink);
  font-weight: 500;
  white-space: nowrap;
}

.popover__trigger[data-tone='accent']:hover,
.popover__trigger[data-tone='accent'][aria-expanded='true'] {
  filter: brightness(1.08);
}

.popover__trigger[data-tone='alarm'],
.popover__trigger[data-tone='alarm']:hover,
.popover__trigger[data-tone='alarm'][aria-expanded='true'] {
  background: var(--numen-alarm-bg);
  color: var(--numen-alarm);
}

.popover__panel {
  position: fixed;
  inset: auto;
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  max-width: calc(100vw - 1rem);
  overflow: hidden;
  background: var(--numen-raised);
  color: var(--numen-ink);
  border: 1px solid var(--numen-panel-border);
  border-radius: var(--numen-radius-popup);
  box-shadow: var(--numen-panel-shadow);
}
</style>
