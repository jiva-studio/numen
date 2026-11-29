<script setup lang="ts">
/**
 * The tabs of a window as windows in columns on one scrolling pane. A window has a header to drag
 * it by: dropped on another window it stacks under it, dropped between columns it gets a column of
 * its own. The edge of a column and the border between two windows of a column are dragged to size.
 */
import { nextTick, ref, watch, type Component } from 'vue'
import {
  reconcile,
  putInNewColumn,
  resizeColumn,
  resizeWin,
  stackUnder,
  type Column,
} from '../model/columns'

interface LayoutTab {
  readonly id: string
  readonly title: string
}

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
const dragging = ref<string | null>(null)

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

function startDrag(id: string, event: DragEvent): void {
  dragging.value = id
  event.dataTransfer?.setData('text/plain', id)
}

function dropOn(id: string): void {
  if (dragging.value) columns.value = stackUnder(columns.value, dragging.value, id)
  dragging.value = null
}

function dropBetween(index: number): void {
  if (dragging.value) columns.value = putInNewColumn(columns.value, dragging.value, index)
  dragging.value = null
}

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
  <div ref="strip" class="strip">
    <div class="gap" :class="{ open: dragging }" @dragover.prevent @drop.prevent="dropBetween(0)" />
    <template v-for="(column, at) in columns" :key="column.id">
      <section class="column" :style="{ width: `${column.width}px` }">
        <template v-for="(win, index) in column.wins" :key="win.id">
          <article
            class="win"
            :class="{ front: win.id === front }"
            :data-win="win.id"
            :style="{ flex: `${win.weight} 1 0` }"
            @pointerdown.capture="win.id !== front && emit('show', win.id)"
            @dragover.prevent
            @drop.prevent.stop="dropOn(win.id)"
          >
            <header draggable="true" @dragstart="startDrag(win.id, $event)" @dragend="dragging = null">
              <span class="title">{{ getTitle(win.id) }}</span>
              <button type="button" aria-label="Close" @click.stop="emit('close', win.id)">×</button>
            </header>
            <div class="body"><component :is="content" :id="win.id" /></div>
          </article>
          <div
            v-if="index < column.wins.length - 1"
            class="row-handle"
            @pointerdown.prevent="sizeWin(column, index, $event)"
          />
        </template>
        <div class="col-handle" @pointerdown.prevent="sizeColumn(column, $event)" />
      </section>
      <div class="gap" :class="{ open: dragging }" @dragover.prevent @drop.prevent="dropBetween(at + 1)" />
    </template>
  </div>
</template>

<style scoped>
.strip {
  display: flex;
  flex: 1;
  min-height: 0;
  overflow-x: auto;
  overflow-y: hidden;
  padding: 0.5rem;
  gap: 0;
}

.gap {
  flex: none;
  inline-size: 0.5rem;
  border-radius: 0.25rem;
  transition: inline-size 120ms;
}

.gap.open {
  inline-size: 3rem;
  background: color-mix(in srgb, var(--numen-accent) 25%, transparent);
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
  border-radius: 0.5rem;
  background: var(--numen-surface);
}

.win.front {
  border-color: var(--numen-accent);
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
