<script setup lang="ts">
/**
 * The heading of a settings page: the path from Settings to the page, drawn as the title. Every
 * crumb before the last is a button that opens its level, the first one, Settings, being the way
 * back; the last crumb is the title of the page and no link. The actions of the page stand at the
 * right of the same line. It heads a SettingsPage.
 */
import type { VNode } from 'vue'
import { ChevronRight } from '@lucide/vue'
import { PLUGIN_WORDS as words } from './words'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{
  path: readonly string[]
}>()

const emit = defineEmits<{
  /** An earlier crumb was chosen, by its index in the path. */
  (e: 'open', level: number): void
}>()

defineSlots<{
  /** The actions of the page. */
  default?(): VNode[]
}>()

/* -------------------------------- Handlers -------------------------------- */
function onOpen(level: number): void {
  emit('open', level)
}
</script>

<template>
  <header class="settings-header">
    <nav class="settings-header__path" :aria-label="words.path">
      <template v-for="(crumb, level) in props.path" :key="level">
        <ChevronRight
          v-if="level > 0"
          class="settings-header__separator"
          aria-hidden="true"
        />
        <button
          v-if="level < props.path.length - 1"
          type="button"
          class="settings-header__crumb"
          @click="onOpen(level)"
        >
          {{ crumb }}
        </button>
        <h1 v-else class="settings-header__title" aria-current="page">{{ crumb }}</h1>
      </template>
    </nav>
    <div v-if="$slots.default" class="settings-header__actions">
      <slot />
    </div>
  </header>
</template>

<style scoped>
.settings-header {
  --crumb-pad: 0.375rem;

  display: flex;
  align-items: center;
  gap: 0.75rem;
  min-block-size: 3.25rem;
  padding-inline: var(--settings-card-pad);
}

.settings-header__path {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 0.125rem;
  min-inline-size: 0;
  color: var(--numen-hushed);
  font-size: var(--numen-title-size);
  font-weight: 600;
  line-height: 1.3;
}

.settings-header__separator {
  flex: none;
  inline-size: 0.875em;
  block-size: 0.875em;
}

.settings-header__crumb {
  flex: none;
  padding: 0.125rem var(--crumb-pad);
  border: none;
  border-radius: var(--numen-radius-tight);
  background: none;
  color: inherit;
  font: inherit;
  cursor: pointer;
  transition: background-color var(--numen-motion-hover) ease;
}

.settings-header__crumb:first-child {
  margin-inline-start: calc(-1 * var(--crumb-pad));
}

.settings-header__crumb:hover {
  background-color: var(--settings-hover-bg);
  color: var(--numen-ink);
}

.settings-header__crumb:focus-visible {
  outline: none;
  box-shadow: 0 0 0 var(--numen-ring-width) var(--numen-ring);
}

.settings-header__title {
  overflow: hidden;
  margin: 0;
  padding-inline: var(--crumb-pad);
  color: var(--numen-ink);
  font: inherit;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.settings-header__title:first-child {
  margin-inline-start: calc(-1 * var(--crumb-pad));
}

.settings-header__actions {
  display: flex;
  flex: none;
  align-items: center;
  gap: 0.75rem;
}
</style>
