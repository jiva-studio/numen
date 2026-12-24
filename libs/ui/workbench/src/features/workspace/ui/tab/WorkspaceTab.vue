<script setup lang="ts">
import { useTemplateRef, type VNode } from 'vue'
import { Tooltip, getContextMenuAnchor, useTooltip } from '@numen/ui'
import type { TabId } from '../../lib/node'
import { WORKSPACE_WORDS } from '../../lib/words'
/* --------------------------------- Props ---------------------------------- */
withDefaults(
  defineProps<{
    tab: TabId
    title: string
    mark?: string | undefined
    isShowing?: boolean
    isFocused?: boolean
  }>(),
  { mark: undefined, isShowing: false, isFocused: false },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'press', pointer: PointerEvent): void
  (event: 'close'): void
  (event: 'menu', pos: { x: number; y: number }): void
}>()

defineSlots<{
  icon(): VNode[]
  mark(props: { mark: string }): VNode[]
}>()

defineExpose({ focus: () => root.value?.focus() })

/* ---------------------------------- State --------------------------------- */
const root = useTemplateRef<HTMLElement>('root')
const markTip = useTooltip()

/* -------------------------------- Handlers -------------------------------- */
const onPointerDown = (event: PointerEvent) => {
  if (event.button !== 0) return
  event.preventDefault()
  ;(event.currentTarget as HTMLElement).focus()
  emit('press', event)
}

function onContextMenu(event: MouseEvent): void {
  emit('menu', getContextMenuAnchor(event))
}
</script>

<template>
  <div
    ref="root"
    class="tab numen text-small text-hushed flex min-w-0 shrink items-center font-sans"
    role="tab"
    :aria-selected="isShowing"
    :tabindex="isShowing ? 0 : -1"
    :data-workspace-tab="tab"
    :data-showing="isShowing || undefined"
    :data-focused="isFocused || undefined"
    style="--wails-draggable: no-drag"
    @pointerdown="onPointerDown"
    @contextmenu.prevent="onContextMenu"
  >
    <span v-if="$slots.icon" class="tab__icon flex shrink-0 items-center">
      <slot name="icon" />
    </span>

    <span class="min-w-0 truncate">{{ title }}</span>

    <slot v-if="mark" name="mark" :mark="mark">
      <span
        class="tab__mark shrink-0"
        role="img"
        :aria-label="mark"
        :aria-describedby="markTip.describedBy.value"
        @mouseenter="markTip.open"
        @mouseleave="markTip.close"
      />
    </slot>

    <button
      class="tab__close rounded-pill shrink-0"
      type="button"
      :tabindex="isShowing ? 0 : -1"
      :aria-label="WORKSPACE_WORDS.closeTab(title)"
      @pointerdown.stop
      @click.stop="emit('close')"
    >
      ×
    </button>

    <Teleport to="body">
      <Tooltip v-if="markTip.at.value && mark" :id="markTip.id" :at="markTip.at.value">
        {{ mark }}
      </Tooltip>
    </Teleport>
  </div>
</template>

<style scoped>
.tab {
  --height: 1.4rem;
  --pad: 0.4rem;
  --widest: 14rem;

  block-size: var(--height);
  max-inline-size: var(--widest);
  padding-inline: var(--pad);
  column-gap: var(--pad);
  cursor: default;
  user-select: none;
  -webkit-user-select: none;
  touch-action: none;
}

.tab[data-showing] {
  background: var(--numen-raised);
  color: var(--numen-ink);
}

:where(.tab__icon) {
  --workspace-icon-width: var(--icon);
  --workspace-icon-min-width: 0;
}

.tab__icon {
  --icon: 0.875rem;

  inline-size: var(--workspace-icon-width);
  min-inline-size: var(--workspace-icon-min-width);
  block-size: var(--icon);
}

.tab__mark {
  --dot: 0.45em;

  inline-size: var(--dot);
  block-size: var(--dot);
  border-radius: 50%;
  background: currentColor;
}

.tab:focus-visible,
.tab__close:focus-visible {
  outline: none;
}

.tab__close {
  --close: 1.1em;

  inline-size: var(--close);
  block-size: var(--close);
  line-height: var(--numen-line-height-none);
  opacity: 0;
}

.tab:hover .tab__close,
.tab[data-showing] .tab__close,
.tab__close:focus-visible {
  opacity: 0.55;
}

.tab__close:hover,
.tab__close:focus-visible {
  opacity: 1;
}
</style>
