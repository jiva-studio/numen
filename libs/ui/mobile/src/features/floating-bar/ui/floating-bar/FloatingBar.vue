<script setup lang="ts">
/**
 * The bar that floats at the foot of a phone screen: the capsule of views,
 * the search, and the agent button with its message field. One part at a time
 * takes the bar: a search moves the capsule and the agent button aside, a
 * message moves the capsule and the search aside. When a page is open over
 * the views, the capsule and the search sink and the page's own buttons (the
 * `page` slot) rise in their place, until a message moves them aside. A pinned message field takes the whole bar
 * and holds the `lead` slot at its start. The bar keeps clear of the home
 * indicator and rises above the on-screen keyboard while one is up.
 */
import { computed } from 'vue'
import { browserKeyboard } from '@/shared/api/keyboard'
import type { AgentTap } from '../../lib/agent'
import { getBarPlaces, getSearchRest } from '../../lib/layout'
import { useKeyboardInset } from '../../model/useKeyboardInset'
import { MessageField } from '../message-field'
import { BarInput } from '../bar-input'
import { ViewCapsule } from '../view-capsule'
import type { FloatingBarProps } from './FloatingBar.types'

const props = withDefaults(defineProps<FloatingBarProps>(), {
  hasPage: false,
  isPinned: false,
  agentLock: 'none',
})

const view = defineModel<string>('view', { default: '' })
const query = defineModel<string>('query', { default: '' })
const isSearching = defineModel<boolean>('searching', { default: false })
const message = defineModel<string>('message', { default: '' })
const isComposing = defineModel<boolean>('composing', { default: false })

const emit = defineEmits<{
  'open-avatar': []
  'choose-view': [id: string]
  send: [text: string]
  record: [step: 'start' | 'stop' | 'cancel']
  locked: [tap: AgentTap]
}>()

const places = computed(() =>
  getBarPlaces({
    isSearching: isSearching.value,
    isComposing: isComposing.value || props.isPinned,
    hasPage: props.hasPage,
  }),
)

const keyboardInset = useKeyboardInset(props.device?.keyboard ?? browserKeyboard)

const searchRest = computed(() => getSearchRest(props.views.length))

function onOpenAvatar(): void {
  emit('open-avatar')
}

function onSend(text: string): void {
  emit('send', text)
}

function onRecord(step: 'start' | 'stop' | 'cancel'): void {
  emit('record', step)
}

function onLocked(tap: AgentTap): void {
  emit('locked', tap)
}
</script>

<template>
  <div class="numen floating-bar" :style="{ '--keyboard': `${keyboardInset}px` }">
    <Transition name="floating-bar-page" @before-leave="$event.toggleAttribute('inert', true)">
      <div
        v-if="!isPinned"
        class="floating-bar__part floating-bar__page"
        :class="`floating-bar--${places.page}`"
        :inert="places.page !== 'shown' || undefined"
      >
        <slot name="page" />
      </div>
    </Transition>
    <div
      class="floating-bar__part"
      :class="`floating-bar--${places.capsule}`"
      :inert="places.capsule !== 'shown' || undefined"
    >
      <ViewCapsule
        v-model="view"
        :views="views"
        :avatar="avatar"
        :label="words.views"
        @open="onOpenAvatar"
        @choose="emit('choose-view', $event)"
      />
    </div>
    <BarInput
      v-model="query"
      v-model:open="isSearching"
      class="floating-bar__part floating-bar__search"
      :class="`floating-bar--${places.search}`"
      :style="{ '--rest': searchRest }"
      :inert="places.search !== 'shown' || undefined"
      :label="words.search"
      :close-label="words.closeSearch"
      :placeholder="words.searchPlaceholder"
      :rest-inset="searchRest"
      :enter-key="words.searchEnterKey"
    />
    <MessageField
      v-model="message"
      v-model:open="isComposing"
      class="floating-bar__part floating-bar__message"
      :class="`floating-bar--${places.agent}`"
      :inert="places.agent !== 'shown' || undefined"
      :is-pinned="isPinned"
      :words="words.message"
      :timer="device?.timer"
      :dictation="device?.dictation"
      :lock="agentLock"
      @send="onSend"
      @record="onRecord"
      @locked="onLocked"
    >
      <template v-if="$slots.lead" #lead><slot name="lead" /></template>
    </MessageField>
  </div>
</template>

<style scoped>
.floating-bar {
  position: relative;
  box-sizing: border-box;
  flex: none;
  min-block-size: var(--numen-float-size);
  margin-inline: 0.75rem;
  margin-block-end: calc(var(--numen-float-bottom) + var(--keyboard));
  transition: margin-block-end var(--numen-motion) var(--numen-easing);
}

.floating-bar__part {
  position: absolute;
  inset-block-end: 0;
  inset-inline-start: 0;
  transition:
    transform var(--numen-motion-float) var(--numen-easing),
    opacity var(--numen-motion-marker) ease;
}

.floating-bar__search {
  inset-inline-end: 0;
}

/* The bar is as high as its message, so what is above the bar moves up with it. */
.floating-bar__message {
  position: relative;
}

.floating-bar__page {
  display: flex;
  gap: 0.5rem;
}

.floating-bar--aside,
.floating-bar--sunk,
.floating-bar-page-enter-from,
.floating-bar-page-leave-to {
  opacity: 0;
  pointer-events: none;
}

.floating-bar--sunk {
  transform: translateY(5.625rem);
}

.floating-bar--aside,
.floating-bar-page-enter-from,
.floating-bar-page-leave-to {
  transform: translateX(-7.5rem) scale(0.9);
}

.floating-bar__search.floating-bar--aside {
  transform: scale(0.5);
  transform-origin: calc(var(--rest) + var(--numen-float-size) / 2) 50%;
}

.floating-bar__message.floating-bar--aside {
  transform: translateX(5.625rem);
}

@media (prefers-reduced-motion: reduce) {
  .floating-bar__part,
  .floating-bar {
    transition: none;
  }
}
</style>
