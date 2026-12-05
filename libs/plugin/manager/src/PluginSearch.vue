<script setup lang="ts">
/**
 * The field that searches the plugin list, with a button that clears it. Escape clears it too.
 */
import { useTemplateRef } from 'vue'
import { Search, X } from '@lucide/vue'
import { Tooltip, useTooltip } from '@numen/ui'
import { PLUGIN_WORDS as words } from './words'

/* ----------------------------- Props & Emits ------------------------------ */
const query = defineModel<string>({ default: '' })

/* --------------------------------- State ---------------------------------- */
const input = useTemplateRef<HTMLInputElement>('input')
const clearTip = useTooltip()

/* -------------------------------- Handlers -------------------------------- */
function onClear(): void {
  query.value = ''
  input.value?.focus()
}
</script>

<template>
  <span class="plugin-search">
    <Search class="plugin-search__icon" :size="16" aria-hidden="true" />
    <input
      ref="input"
      v-model="query"
      type="search"
      :placeholder="words.searchPlugins"
      class="plugin-search__input"
      :aria-label="words.searchPluginsLabel"
      @keydown.esc="onClear"
    />
    <button
      v-if="query !== ''"
      type="button"
      class="plugin-search__clear"
      :aria-label="words.clearSearch"
      :aria-describedby="clearTip.describedBy.value"
      @mouseenter="clearTip.open"
      @mouseleave="clearTip.close"
      @focus="clearTip.open"
      @blur="clearTip.close"
      @click="onClear"
    >
      <X :size="14" aria-hidden="true" />
    </button>
    <Teleport to="body">
      <Tooltip v-if="clearTip.at.value && query !== ''" :id="clearTip.id" :at="clearTip.at.value">
        {{ words.clearSearch }}
      </Tooltip>
    </Teleport>
  </span>
</template>

<style scoped>
.plugin-search {
  position: relative;
  display: flex;
  align-items: center;
  inline-size: var(--settings-control);
}

.plugin-search__icon {
  position: absolute;
  inset-inline-start: 0.75rem;
  color: var(--numen-hushed);
  pointer-events: none;
}

.plugin-search__input {
  box-sizing: border-box;
  appearance: none;
  inline-size: 100%;
  block-size: var(--numen-action-size);
  padding: 0 2.25rem;
  border: var(--numen-stroke) solid var(--numen-rule);
  border-radius: var(--numen-radius);
  background-color: var(--numen-field-bg);
  color: var(--numen-ink);
  font-family: inherit;
  font-size: var(--numen-text-2);
}

.plugin-search__input::-webkit-search-cancel-button {
  display: none;
  -webkit-appearance: none;
}

.plugin-search__input:focus {
  outline: var(--numen-stroke) solid var(--numen-accent);
}

.plugin-search__clear {
  position: absolute;
  inset-inline-end: 0.375rem;
  display: inline-grid;
  place-items: center;
  inline-size: 1.5rem;
  block-size: 1.5rem;
  padding: 0;
  border: none;
  border-radius: var(--numen-radius-tight);
  background: none;
  color: var(--numen-hushed);
  cursor: pointer;
}

.plugin-search__clear:hover {
  background-color: var(--settings-hover-bg);
  color: var(--numen-ink);
}
</style>
