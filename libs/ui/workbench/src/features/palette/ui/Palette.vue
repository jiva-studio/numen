<script setup lang="ts">
/**
 * The command palette: a search field and the grouped results for its text.
 *
 * It takes groups of items and emits the chosen item and the requested action.
 * Keyboard focus stays in the field, the highlighted item is announced to
 * screen readers, and the content behind the palette is inert while it is open.
 *
 * With `multi` it asks for several items from one list instead: Enter, a click and the action key emit
 * a toggle for the highlighted row, or a create for the row that makes an item from the typed text, and
 * the palette stays open.
 *
 * A `words.heading` is the question the field answers: a label above the field, outside the list, that names
 * the field and is read out when it changes.
 *
 * Enter with no row to choose emits `submit` with the text as typed, for a step that is a line of text.
 *
 * `data-palette` marks each part of the panel by name: the backdrop, `panel`, `crumb`,
 * `field`, `announcement`, `nothing`, `key` and `more`. The list below the field marks
 * its own parts.
 */
import { computed, useId, useTemplateRef, type VNode } from 'vue'
import { getUserAgent } from '@/shared/api/dom'
import PaletteKeyHints from './PaletteKeyHints.vue'
import { PaletteActions } from './palette-actions'
import { PaletteField } from './palette-field'
import { PaletteFrame } from './palette-frame'
import { PaletteResults } from './palette-results'
import { getCommandKeyChord } from '../lib/keys'
import { resolvePaletteWords } from '../lib/words'
import { usePaletteController, type PaletteEvents } from '../model/usePaletteController'
import type { PaletteProps } from './Palette.types'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<PaletteProps>(), {
  groups: () => [],
  isOpen: false,
  isBusy: false,
  words: () => ({}),
  step: '',
  opensOn: '',
  from: null,
  to: 'body',
  actionKey: () => getCommandKeyChord(getUserAgent()),
})

const searchQuery = defineModel<string>({ default: '' })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<PaletteEvents>()

defineSlots<{
  /**
   * Rendered before a row's text. Space for it is reserved on every row once
   * the slot is filled, so the text aligns down the list whether or not a row
   * renders anything.
   */
  icon(props: { id: string }): VNode[]
  /** Rendered when there is no group to show. */
  silence(): VNode[]
}>()

/* ---------------------------------- State --------------------------------- */
const uid = useId()

const shown = computed(() => resolvePaletteWords(props.words))

const field = useTemplateRef<InstanceType<typeof PaletteField>>('field')
const results = useTemplateRef<InstanceType<typeof PaletteResults>>('results')

const {
  placed,
  announcement,
  here,
  actions,
  hinted,
  panel,
  handlers,
} = usePaletteController(props, searchQuery, emit, { field, results })
</script>

<template>
  <PaletteFrame
    v-if="isOpen"
    :name="shown.name"
    :to="to"
    @keydown="handlers.onKeydown"
    @ground="panel.onBackdrop"
    @press="panel.onPress"
  >
    <p
      v-if="shown.heading"
      :id="`${uid}-heading`"
      class="palette__heading caps-numen text-small text-hushed"
      data-palette="heading"
    >
      {{ shown.heading }}
    </p>

    <PaletteField
      ref="field"
      v-model="searchQuery"
      :uid="uid"
      :here="panel.open.value ? -1 : here"
      :is-expanded="placed.length !== 0"
      :is-busy="isBusy"
      :placeholder="multi?.placeholder ?? shown.placeholder"
      :name="shown.name"
      :crumb="shown.crumb"
      :heading-id="shown.heading ? `${uid}-heading` : undefined"
    />

    <!-- What a search returned, where it returned nothing. It
         stands here for as long as the palette does, so what lands in it is
         read out. -->
    <span class="sr-only" aria-live="polite" data-palette="announcement">
      {{ [shown.heading, announcement].filter(Boolean).join('. ') }}
    </span>

    <PaletteResults
      v-if="placed.length"
      ref="results"
      :groups="placed"
      :here="here"
      :uid="uid"
      :name="shown.name"
      :is-multiple="multi !== undefined"
      @point-at="handlers.onOver"
      @choose="handlers.onChooseAt"
    >
      <template v-if="$slots.icon && !multi" #icon="{ id }">
        <slot name="icon" :id="id" />
      </template>
    </PaletteResults>

    <p
      v-else-if="$slots.silence"
      class="palette__nothing text-hushed px-2 py-1.5"
      data-palette="nothing"
    >
      <slot name="silence" />
    </p>

    <!-- Everything the lit item offers, by name. It is over the foot of
         the palette, and the list underneath stays where it was. -->
    <PaletteActions
      v-if="panel.open.value"
      :open="panel.open.value"
      @update:open="handlers.onSetPanelOpen"
      :actions="actions"
      :words="shown.actions"
      @choose="panel.chooseAction"
    />

    <!-- The actions of the highlighted item. An item with one action shows
         one key, and the last word opens the rest. -->
    <PaletteKeyHints
      v-if="actions.length"
      :hinted="hinted"
      :action-key="actionKey"
      :name="shown.actions.name"
    />
  </PaletteFrame>
</template>

<style scoped>
/* The question is small print over the field, as a group's name is over its rows. */
.palette__heading {
  margin: 0;
  padding: 0.15rem 0.5rem;
}

/* The border below the field belongs to the element that follows it. */
.palette__nothing {
  margin: 0;
  border-block-start: var(--numen-stroke) solid var(--numen-panel-border);
}
</style>
