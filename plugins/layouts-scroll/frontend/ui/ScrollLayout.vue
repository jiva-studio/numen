<script setup lang="ts">
/**
 * The tabs of a window as windows in columns on one scrolling pane. A window has a header to drag
 * it by. While one is dragged, the place it will take is drawn as an empty column between two
 * columns, or as an empty window above or under the window the pointer is over. The edge of a
 * column and the border between two windows of a column are dragged to size.
 */
import { nextTick, ref, watch, type Component } from 'vue'
import {
  reconcile,
  putInNewColumn,
  resizeColumn,
  resizeWin,
  stackAt,
  type Column,
  type Placement,
} from '../model/columns'

interface LayoutTab {
  readonly id: string
  readonly title: string
}

/** Where a dragged window lands: in a column of its own at a gap, or in a stack next to a window. */
type Drop =
  | { readonly kind: 'column'; readonly index: number }
  | { readonly kind: 'stack'; readonly win: string; readonly placement: Placement }

const props = defineProps<{
  tabs: readonly LayoutTab[]
  front?: string | undefined
  content: Component
}>()
const emit = defineEmits<{
  (event: 'show', id: string): void
  (event: 'close', id: string): void
}>()

const strip = ref<HTMLElement>()
const columns = ref<Column[]>([])
/** The window being dragged; set a frame after the drag starts, so the browser takes its picture first. */
const dragging = ref<string | null>(null)
const drop = ref<Drop | null>(null)
let dragged: string | null = null

const getTitle = (id: string): string => props.tabs.find((one) => one.id === id)?.title ?? id

watch(
  () => props.tabs.map((one) => one.id).join('\u0000'),
  () => {
    columns.value = reconcile(
      columns.value,
      props.tabs.map((one) => one.id),
      props.front,
    )
  },
  { immediate: true },
)

watch(
  () => props.front,
  async (id) => {
    await nextTick()
    strip.value
      ?.querySelector(`[data-win="${CSS.escape(id ?? '')}"]`)
      ?.scrollIntoView({ inline: 'nearest', block: 'nearest', behavior: 'smooth' })
  },
  { immediate: true, flush: 'post' },
)

/* --------------------------------- Dragging -------------------------------- */
function startDrag(id: string, event: DragEvent): void {
  dragged = id
  const transfer = event.dataTransfer
  if (transfer) {
    transfer.effectAllowed = 'move'
    transfer.setData('text/plain', id)
    const picture = (event.currentTarget as HTMLElement).closest('article')
    if (picture) {
      const box = picture.getBoundingClientRect()
      transfer.setDragImage(picture, event.clientX - box.left, event.clientY - box.top)
    }
  }
  requestAnimationFrame(() => {
    if (dragged === id) dragging.value = id
  })
}

function endDrag(): void {
  dragged = null
  dragging.value = null
  drop.value = null
}

function setDrop(next: Drop | null): void {
  const now = drop.value
  const isSame =
    now === next ||
    (now !== null &&
      next !== null &&
      now.kind === next.kind &&
      (now.kind === 'column'
        ? next.kind === 'column' && now.index === next.index
        : next.kind === 'stack' && now.win === next.win && now.placement === next.placement))
  if (!isSame) drop.value = next
}

function overWin(id: string, event: DragEvent): void {
  if (!dragged || dragged === id) return setDrop(null)
  const box = (event.currentTarget as HTMLElement).getBoundingClientRect()
  const placement: Placement = event.clientY < box.top + box.height / 2 ? 'before' : 'after'
  setDrop({ kind: 'stack', win: id, placement })
}

function overGap(index: number): void {
  if (dragged) setDrop({ kind: 'column', index })
}

function finishDrop(): void {
  const target = drop.value
  if (dragged && target) {
    columns.value =
      target.kind === 'column'
        ? putInNewColumn(columns.value, dragged, target.index)
        : stackAt(columns.value, dragged, target.win, target.placement)
  }
  endDrag()
}

const isGhost = (id: string, placement: Placement): boolean =>
  drop.value?.kind === 'stack' && drop.value.win === id && drop.value.placement === placement

const isGap = (index: number): boolean =>
  drop.value?.kind === 'column' && drop.value.index === index

/* --------------------------------- Sizing ---------------------------------- */
/** Follows the pointer from the press on a handle until it is released. */
function track(event: PointerEvent, move: (dx: number, dy: number) => void): void {
  const target = event.currentTarget as HTMLElement
  const from = { x: event.clientX, y: event.clientY }
  target.setPointerCapture(event.pointerId)
  const onMove = (next: PointerEvent): void => move(next.clientX - from.x, next.clientY - from.y)
  const onUp = (): void => {
    target.removeEventListener('pointermove', onMove)
    target.removeEventListener('pointerup', onUp)
  }
  target.addEventListener('pointermove', onMove)
  target.addEventListener('pointerup', onUp)
}

function sizeColumn(column: Column, event: PointerEvent): void {
  const width = column.width
  track(event, (dx) => {
    columns.value = resizeColumn(columns.value, column.id, width + dx)
  })
}

function sizeWin(column: Column, index: number, event: PointerEvent): void {
  const height = (event.currentTarget as HTMLElement).parentElement?.clientHeight || 1
  const sum = column.wins.reduce((total, win) => total + win.weight, 0)
  const start = columns.value
  track(event, (_dx, dy) => {
    columns.value = resizeWin(start, column.id, index, (dy / height) * sum)
  })
}
</script>

<template>
  <div
    ref="strip"
    class="strip"
    :class="{ dragging }"
    @dragover.prevent="setDrop(null)"
    @drop.prevent="endDrag"
  >
    <div
      class="gap"
      :class="{ open: dragging, active: isGap(0) }"
      @dragover.prevent.stop="overGap(0)"
      @drop.prevent.stop="finishDrop"
    >
      <span />
    </div>
    <template v-for="(column, at) in columns" :key="column.id">
      <section class="column" :style="{ width: `${column.width}px` }">
        <template v-for="(win, index) in column.wins" :key="win.id">
          <div v-if="isGhost(win.id, 'before')" class="ghost-win" />
          <article
            class="win"
            :class="{ front: win.id === front, lifted: win.id === dragging }"
            :data-win="win.id"
            :style="{ flex: `${win.weight} 1 0` }"
            @pointerdown.capture="win.id !== front && emit('show', win.id)"
            @dragover.prevent.stop="overWin(win.id, $event)"
            @drop.prevent.stop="finishDrop"
          >
            <header
              draggable="true"
              @dragstart="startDrag(win.id, $event)"
              @dragend="endDrag"
            >
              <span class="title">{{ getTitle(win.id) }}</span>
              <button type="button" aria-label="Close" @click.stop="emit('close', win.id)">×</button>
            </header>
            <div class="body"><component :is="content" :id="win.id" /></div>
          </article>
          <div v-if="isGhost(win.id, 'after')" class="ghost-win" />
          <div
            v-if="index < column.wins.length - 1"
            class="row-handle"
            @pointerdown.prevent="sizeWin(column, index, $event)"
          />
        </template>
        <div class="col-handle" @pointerdown.prevent="sizeColumn(column, $event)" />
      </section>
      <div
        class="gap"
        :class="{ open: dragging, active: isGap(at + 1) }"
        @dragover.prevent.stop="overGap(at + 1)"
        @drop.prevent.stop="finishDrop"
      >
        <span />
      </div>
    </template>
  </div>
</template>

<style scoped>
.strip {
  --scroll-accent: var(--numen-accent);
  --scroll-radius: 0.625rem;
  display: flex;
  flex: 1;
  min-height: 0;
  overflow-x: auto;
  overflow-y: hidden;
  padding: 0.5rem;
}

/* The place between two columns. Closed it is a thin gutter; while a window is dragged it opens to a
   line, and under the pointer it opens to the empty column the window would take. */
.gap {
  display: flex;
  flex: none;
  inline-size: 0.5rem;
  transition: inline-size 160ms cubic-bezier(0.2, 0, 0, 1);
}

.gap > span {
  flex: 1;
  margin-block: 0;
  border: 2px dashed transparent;
  border-radius: var(--scroll-radius);
  background: transparent;
  transition:
    background-color 160ms,
    border-color 160ms,
    margin 160ms;
}

.gap.open {
  inline-size: 1.75rem;
}

.gap.open > span {
  margin-inline: calc(0.875rem - 1px);
  border: 0;
  border-radius: 1px;
  background: color-mix(in srgb, var(--scroll-accent) 40%, transparent);
}

.gap.open.active {
  inline-size: 18rem;
}

.gap.open.active > span {
  margin-inline: 0.25rem;
  border: 2px dashed var(--scroll-accent);
  border-radius: var(--scroll-radius);
  background: color-mix(in srgb, var(--scroll-accent) 14%, transparent);
}

.column {
  position: relative;
  display: flex;
  flex: none;
  flex-direction: column;
  min-height: 0;
}

.win {
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow: hidden;
  border: 1px solid var(--numen-rule);
  border-radius: var(--scroll-radius);
  background: var(--numen-surface);
  transition:
    opacity 140ms,
    transform 140ms;
}

.win.front {
  border-color: var(--scroll-accent);
}

/* The window in the hand: the place it left stays, dimmed, so the others do not jump. */
.win.lifted {
  opacity: 0.35;
  transform: scale(0.985);
}

/* The empty window the dragged one would become, above or under the one the pointer is over. */
.ghost-win {
  flex: 0.6 1 0;
  min-height: 4rem;
  margin-block: 0.25rem;
  border: 2px dashed var(--scroll-accent);
  border-radius: var(--scroll-radius);
  background: color-mix(in srgb, var(--scroll-accent) 14%, transparent);
  animation: ghost-in 140ms cubic-bezier(0.2, 0, 0, 1);
}

@keyframes ghost-in {
  from {
    opacity: 0;
    transform: scaleY(0.6);
  }
}

header {
  display: flex;
  flex: none;
  align-items: center;
  gap: 0.5rem;
  padding: 0.25rem 0.5rem;
  border-block-end: 1px solid var(--numen-rule);
  background: var(--numen-raised);
  color: var(--numen-ink);
  cursor: grab;
  user-select: none;
}

header:active {
  cursor: grabbing;
}

.title {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.8125rem;
}

button {
  border: 0;
  background: none;
  color: var(--numen-hushed);
  font-size: 1rem;
  line-height: 1;
  cursor: pointer;
}

.body {
  position: relative;
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
  overflow: auto;
}

/* What is inside a window must not take the drag from the window while one is dragged. */
.strip.dragging .body {
  pointer-events: none;
}

.row-handle {
  flex: none;
  block-size: 0.5rem;
  cursor: row-resize;
}

.col-handle {
  position: absolute;
  inset-block: 0;
  inset-inline-end: -0.5rem;
  inline-size: 0.5rem;
  cursor: col-resize;
  z-index: 1;
}
</style>
