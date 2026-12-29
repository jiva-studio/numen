<script setup lang="ts">
/**
 * The input of the bar, for a search or for what an action asks, such as the title of a new note.
 * One pill that is a round button with a magnifier while closed, resting where the bar puts it, and stretches to
 * both ends of the bar when opened: the magnifier fades into Back at its start and the field appears inside it.
 * Opening moves focus into the field; Back or Escape closes it, empties it and gives focus to the button. The Enter
 * key, which the keyboard of the phone names by `enterKey`, is emitted as `enter`.
 */
import { ChevronLeft, Search } from '@lucide/vue'
import { useTemplateRef, watch } from 'vue'

withDefaults(
  defineProps<{
    label: string
    closeLabel: string
    placeholder: string
    restInset?: string
    enterKey?: 'search' | 'done' | undefined
  }>(),
  { restInset: '0rem', enterKey: 'search' },
)

const query = defineModel<string>({ default: '' })

const isOpen = defineModel<boolean>('open', { default: false })

const emit = defineEmits<{ enter: [] }>()

const field = useTemplateRef<HTMLInputElement>('field')
const button = useTemplateRef<HTMLButtonElement>('button')

watch(
  isOpen,
  (open) => {
    if (open) field.value?.focus()
  },
  { flush: 'post' },
)

function onToggle(): void {
  if (isOpen.value) close()
  else isOpen.value = true
}

function onKeyDown(event: KeyboardEvent): void {
  if (event.key === 'Enter' && !event.isComposing) emit('enter')
  if (event.key !== 'Escape') return
  event.preventDefault()
  close()
  button.value?.focus()
}

function close(): void {
  isOpen.value = false
  query.value = ''
}
</script>

<template>
  <div class="numen bar-input" :class="{ 'bar-input--open': isOpen }">
    <div class="bar-input__pill glass-numen" :style="{ '--search-rest': restInset }">
      <label class="bar-input__field" :inert="!isOpen || undefined">
        <span class="bar-input__label">{{ label }}</span>
        <input
          ref="field"
          v-model="query"
          class="bar-input__input"
          type="search"
          :enterkeyhint="enterKey"
          :placeholder="placeholder"
          @keydown="onKeyDown"
        />
      </label>
      <button
        ref="button"
        type="button"
        class="bar-input__button"
        :aria-label="isOpen ? closeLabel : label"
        :aria-expanded="isOpen"
        @click="onToggle"
      >
        <Search class="bar-input__icon bar-input__icon--search" :size="22" aria-hidden="true" />
        <ChevronLeft class="bar-input__icon bar-input__icon--back" :size="22" aria-hidden="true" />
      </button>
    </div>
  </div>
</template>

<style scoped>
.bar-input {
  position: relative;
  block-size: var(--numen-float-size);
  pointer-events: none;
}

.bar-input__pill {
  position: absolute;
  inset-block: 0;
  inset-inline-start: var(--search-rest);
  box-sizing: border-box;
  inline-size: var(--numen-float-size);
  border-radius: var(--numen-radius-pill);
  pointer-events: auto;
  transition:
    inset-inline-start var(--numen-motion-page) var(--numen-easing),
    inline-size var(--numen-motion-page) var(--numen-easing);
}

.bar-input--open .bar-input__pill {
  inset-inline-start: 0rem;
  inline-size: 100%;
}

.bar-input__button {
  position: absolute;
  inset-block: 0;
  inset-inline-start: 0;
  inline-size: calc(var(--numen-float-size) - 0.125rem);
  padding: 0;
  border: 0;
  border-radius: var(--numen-radius-pill);
  background: transparent;
  color: var(--numen-ink);
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
  transition:
    inset-inline-start var(--numen-motion-page) var(--numen-easing),
    inline-size var(--numen-motion-page) var(--numen-easing),
    color var(--numen-motion) ease;
}

.bar-input--open .bar-input__button {
  inset-inline-start: 0.125rem;
  inline-size: 2.5rem;
  color: var(--numen-hushed);
}

.bar-input__button:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: 0.125rem;
}

.bar-input__icon {
  position: absolute;
  inset: 0;
  margin: auto;
  transition:
    opacity var(--numen-motion) ease,
    transform var(--numen-motion) var(--numen-easing);
}

.bar-input--open .bar-input__icon--search,
.bar-input:not(.bar-input--open) .bar-input__icon--back {
  opacity: 0;
  transform: scale(0.6);
}

.bar-input__field {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  box-sizing: border-box;
  padding: 0 1.125rem 0.125rem 2.5rem;
  opacity: 0;
  transition: opacity var(--numen-motion-hover) ease;
}

.bar-input--open .bar-input__field {
  opacity: 1;
  transition: opacity var(--numen-motion) ease var(--numen-motion-hover);
}

.bar-input__label {
  position: absolute;
  inline-size: 0.0625rem;
  block-size: 0.0625rem;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

.bar-input__input {
  flex: 1;
  min-inline-size: 0;
  border: 0;
  background: transparent;
  color: var(--numen-ink);
  font: inherit;
  font-size: var(--numen-phone-text);
  outline: none;
}

.bar-input__input::-webkit-search-cancel-button {
  display: none;
}

@media (prefers-reduced-motion: reduce) {
  .bar-input__pill,
  .bar-input__button,
  .bar-input__icon,
  .bar-input__field,
  .bar-input--open .bar-input__field {
    transition: none;
  }
}
</style>
