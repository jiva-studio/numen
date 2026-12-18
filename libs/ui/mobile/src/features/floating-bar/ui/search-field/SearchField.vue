<script setup lang="ts">
/**
 * A search that grows out of its round button. Closed, it is the button with a
 * magnifier, resting where the bar puts it. Opened, the button moves to the
 * start and turns into Back, and a field unrolls from it across the rest of
 * the bar with the typing in it. Opening moves focus into the field; Back or
 * Escape closes it, empties it and gives focus to the button.
 */
import { ChevronLeft, Search } from '@lucide/vue'
import { useTemplateRef, watch } from 'vue'

withDefaults(
  defineProps<{
    label: string
    closeLabel: string
    placeholder: string
    restInset?: string
  }>(),
  { restInset: '0rem' },
)

const query = defineModel<string>({ default: '' })

const isOpen = defineModel<boolean>('open', { default: false })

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
  <div class="numen search-field" :class="{ 'search-field--open': isOpen }">
    <button
      ref="button"
      type="button"
      class="search-field__button glass-numen"
      :style="{ insetInlineStart: isOpen ? '0.25rem' : restInset }"
      :aria-label="isOpen ? closeLabel : label"
      :aria-expanded="isOpen"
      @click="onToggle"
    >
      <Search class="search-field__icon search-field__magnifier" :size="22" aria-hidden="true" />
      <ChevronLeft class="search-field__icon search-field__back" :size="22" aria-hidden="true" />
    </button>
    <label class="search-field__field glass-numen" :inert="!isOpen || undefined">
      <Search class="search-field__hint" :size="20" aria-hidden="true" />
      <span class="search-field__label">{{ label }}</span>
      <input
        ref="field"
        v-model="query"
        class="search-field__input"
        type="search"
        enterkeyhint="search"
        :placeholder="placeholder"
        @keydown="onKeyDown"
      />
    </label>
  </div>
</template>

<style scoped>
.search-field {
  position: relative;
  block-size: var(--numen-float-size);
  pointer-events: none;
}

.search-field__button {
  position: absolute;
  z-index: 1;
  inset-block-start: 0;
  inline-size: var(--numen-float-size);
  block-size: var(--numen-float-size);
  padding: 0;
  border-radius: var(--numen-radius-pill);
  color: var(--numen-ink);
  cursor: pointer;
  pointer-events: auto;
  -webkit-tap-highlight-color: transparent;
  transition: inset-inline-start var(--numen-motion-float) var(--numen-easing);
}

.search-field--open .search-field__button {
  inset-block-start: 0.25rem;
  inline-size: 2.5rem;
  block-size: 2.5rem;
  border: 0;
  background: transparent;
  box-shadow: none;
  color: var(--numen-hushed);
  backdrop-filter: none;
}

.search-field__button:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: 0.125rem;
}

.search-field__icon {
  position: absolute;
  inset: 0;
  margin: auto;
  transition:
    opacity var(--numen-motion-marker) ease,
    transform var(--numen-motion-marker) var(--numen-easing);
}

.search-field__back {
  opacity: 0;
  transform: rotate(90deg);
}

.search-field--open .search-field__magnifier {
  opacity: 0;
  transform: rotate(-90deg);
}

.search-field--open .search-field__back {
  opacity: 1;
  transform: none;
}

.search-field__field {
  position: absolute;
  inset-block-start: 0;
  inset-inline: 0;
  display: flex;
  gap: 0.625rem;
  align-items: center;
  box-sizing: border-box;
  block-size: var(--numen-float-size);
  padding: 0 1.125rem 0 3.625rem;
  border-radius: var(--numen-radius-pill);
  opacity: 0;
  clip-path: inset(0 100% 0 0 round 1.75rem);
  transition:
    clip-path var(--numen-motion-float) var(--numen-easing),
    opacity var(--numen-motion-marker) ease;
}

.search-field--open .search-field__field {
  opacity: 1;
  clip-path: inset(-3rem round 4.75rem);
  pointer-events: auto;
  transition-delay: 80ms;
}

.search-field__hint {
  flex: none;
  color: var(--numen-hushed);
}

.search-field__label {
  position: absolute;
  inline-size: 0.0625rem;
  block-size: 0.0625rem;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

.search-field__input {
  flex: 1;
  min-inline-size: 0;
  border: 0;
  background: transparent;
  color: var(--numen-ink);
  font: inherit;
  font-size: var(--numen-phone-text);
  outline: none;
}

.search-field__input::-webkit-search-cancel-button {
  display: none;
}

@media (prefers-reduced-motion: reduce) {
  .search-field__button,
  .search-field__icon,
  .search-field__field {
    transition: none;
  }
}
</style>
