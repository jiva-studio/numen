<script setup lang="ts">
/**
 * A list setting, drawn as a card of its own. The name is the title of the card; the card header holds
 * the info button that opens the details of the setting, the mark of a setting a health item names, the
 * Reset action while the list differs from its default, and the Add button. The description stands under
 * the header, and each item is a row with its value and a remove button.
 *
 * Add opens one more row, at the end, with its text field focused. Enter or leaving the field commits the
 * text as the last item; Escape, or text that is blank or already in the list, adds nothing.
 */
import { computed, nextTick, onMounted, ref, useTemplateRef, watch } from 'vue'
import { Info, Plus, RotateCcw, Trash2, TriangleAlert } from '@lucide/vue'
import { CardAction, IslandCard, Tooltip, useTooltip } from '@numen/ui'
import InfoPopover from '@/shared/ui/setting-row/InfoPopover.vue'
import RowAction from '@/shared/ui/setting-row/RowAction.vue'
import { WORDS as sharedWords } from '@/shared/ui/words'
import { useListEntry } from '../../model/useListEntry'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{
  at: string
  name: string
  detail: string
  details?: string | undefined
  items: readonly string[]
  isMarked?: boolean
  focus?: object | null
  isChanged?: boolean
  words: {
    readonly listAdd: string
    readonly listNew: string
    readonly listNone: string
    readonly listRemove: (item: string) => string
  }
}>()

const emit = defineEmits<{
  add: [item: string]
  remove: [item: string]
  reset: []
}>()

/* --------------------------------- State ---------------------------------- */
const tip = useTooltip()
const card = useTemplateRef<InstanceType<typeof IslandCard>>('card')
const field = useTemplateRef<HTMLInputElement>('field')
const infoButton = useTemplateRef<InstanceType<typeof RowAction>>('infoButton')
const isInfoOpen = ref(false)
const { isAdding, text, start, input, commit, discard } = useListEntry({
  getItems: () => props.items,
  onAdd: (one) => emit('add', one),
})
const listId = computed(() => `settings-${props.at}`)
const trimmedDetail = computed(() => props.detail.trim())
const detailId = computed(() => (trimmedDetail.value ? `${listId.value}-detail` : undefined))
const trimmedDetails = computed(() => props.details?.trim() ?? '')

/* --------------------------------- Hooks ---------------------------------- */
onMounted(() => {
  if (props.focus) scrollIntoView()
})

watch(
  () => props.focus,
  (focus) => {
    if (focus) scrollIntoView()
  },
  { flush: 'post' },
)

/* -------------------------------- Handlers -------------------------------- */
function onAdd(): void {
  start()
  focusField()
}

function onEnter(): void {
  commit()
  focusAdd()
}

function onEscape(): void {
  discard()
  focusAdd()
}

function onInput(event: Event): void {
  input((event.target as HTMLInputElement).value)
}

function onCloseInfo(isFocusReturned: boolean): void {
  isInfoOpen.value = false
  if (isFocusReturned) getElement(infoButton.value?.$el)?.focus()
}

/* -------------------------------- Helpers --------------------------------- */
function getElement(value: unknown): HTMLElement | null {
  return value instanceof HTMLElement ? value : null
}

function focusField(): void {
  nextTick(() => field.value?.focus()).catch(() => undefined)
}

function focusAdd(): void {
  getElement(card.value?.$el)
    ?.querySelector<HTMLElement>('header .card-action--primary')
    ?.focus()
}

function scrollIntoView(): void {
  getElement(card.value?.$el)?.scrollIntoView({ block: 'center' })
}
</script>

<template>
  <IslandCard ref="card" :title="name" :data-marked="isMarked ? '' : undefined">
    <template #aside>
      <RowAction
        v-if="trimmedDetails"
        ref="infoButton"
        class="settings__action"
        :label="sharedWords.aboutSetting(name)"
        aria-haspopup="dialog"
        :aria-expanded="isInfoOpen"
        @click="isInfoOpen = !isInfoOpen"
      >
        <Info :size="14" aria-hidden="true" />
      </RowAction>
      <TriangleAlert
        v-if="isMarked"
        class="settings__mark"
        :size="14"
        :stroke-width="1.75"
        aria-hidden="true"
      />
      <RowAction
        v-if="isChanged"
        class="settings__action"
        :label="sharedWords.resetSettingOf(name)"
        @click="emit('reset')"
      >
        <RotateCcw :size="14" aria-hidden="true" />
      </RowAction>
      <CardAction is-primary is-label-kept :label="words.listAdd" @click="onAdd">
        <Plus :size="14" aria-hidden="true" />
      </CardAction>
    </template>

    <p v-if="trimmedDetail" :id="detailId" class="settings__detail">{{ trimmedDetail }}</p>

    <ul class="settings__list" :aria-label="name" :aria-describedby="detailId">
      <li v-for="one in items" :key="one" class="settings__list-row">
        <span
          class="settings__list-value"
          @mouseenter="tip.open($event, one)"
          @mouseleave="tip.close"
          >{{ one }}</span
        >
        <RowAction :label="words.listRemove(one)" @click="emit('remove', one)">
          <Trash2 :size="14" aria-hidden="true" />
        </RowAction>
      </li>
      <li v-if="isAdding" class="settings__list-row">
        <input
          ref="field"
          type="text"
          :value="text"
          :aria-label="words.listNew"
          class="settings__list-input"
          @input="onInput"
          @keydown.enter.prevent="onEnter"
          @keydown.escape.prevent="onEscape"
          @blur="commit"
        />
      </li>
    </ul>
    <p v-if="items.length === 0 && !isAdding" class="settings__none">{{ words.listNone }}</p>

    <InfoPopover
      v-if="isInfoOpen"
      :name="name"
      :text="trimmedDetails"
      :anchor="getElement(infoButton?.$el)"
      :from="getElement(card?.$el)"
      @close="onCloseInfo"
    />
    <Teleport to="body">
      <Tooltip v-if="tip.at.value && tip.text.value" :id="tip.id" :at="tip.at.value">
        {{ tip.text.value }}
      </Tooltip>
    </Teleport>
  </IslandCard>
</template>

<style scoped>
.settings__action {
  margin-block: -0.25rem;
}

.settings__mark {
  flex: none;
  color: var(--numen-alarm);
}

.settings__detail {
  margin: 0;
  padding-block: var(--settings-row-pad);
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.settings__list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.settings__list-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--settings-near);
  box-sizing: border-box;
  min-block-size: var(--settings-row-min);
  padding-block: var(--settings-row-pad);
}

.settings__list-row + .settings__list-row {
  border-block-start: var(--numen-stroke) solid var(--numen-rule);
}

.settings__list-value {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-inline-size: 0;
  color: var(--numen-ink);
  font-size: var(--numen-text-2);
}

.settings__list-input {
  --pad: 0.25rem 0.625rem;
  grid-column: 1 / -1;
  box-sizing: border-box;
  min-inline-size: 0;
  block-size: var(--numen-action-size);
  padding: var(--pad);
  background-color: var(--numen-field-bg);
  border: var(--numen-stroke) solid var(--numen-field-border);
  border-radius: var(--numen-radius);
  color: var(--numen-ink);
  font-family: inherit;
  font-size: var(--numen-text-2);
}

.settings__list-input:focus {
  outline: var(--numen-stroke) solid var(--numen-accent);
}

.settings__none {
  margin: 0;
  padding-block: var(--settings-row-pad);
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}
</style>
