<script setup lang="ts">
/**
 * The header of a plugin page: the category icon, the name with its version and id, and the
 * description. The enabled switch is in the heading of the page.
 */
import { computed } from 'vue'
import { getCategoryIcon } from './categoryIcons'
import { getPluginCategory } from './filter'
import { isOfficialPlugin, type ManagedPlugin } from './plugins'
import { PLUGIN_WORDS as words } from './words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  plugin: ManagedPlugin
}>()

/* --------------------------------- State ---------------------------------- */
const icon = computed(() => getCategoryIcon(getPluginCategory(props.plugin)))
const isOfficial = computed(() => isOfficialPlugin(props.plugin))
const provenance = computed(() => props.plugin.provenance ?? null)
</script>

<template>
  <div class="plugin-header">
    <component
      :is="icon"
      class="plugin-header__glyph"
      :size="32"
      :stroke-width="1.5"
      aria-hidden="true"
    />
    <div class="plugin-header__heading">
      <h2 class="plugin-header__title">{{ props.plugin.name }}</h2>
      <span
        v-if="isOfficial"
        class="plugin-header__badge plugin-header__badge--official"
        :title="words.pluginBadgeOfficialTitle"
      >
        {{ words.pluginBadgeOfficial }}
      </span>
      <a
        v-if="provenance?.commitUrl"
        class="plugin-header__badge plugin-header__badge--verified"
        :href="provenance.commitUrl"
        target="_blank"
        rel="noopener"
        :title="words.pluginBadgeVerifiedTitle"
      >
        {{ words.pluginBadgeVerified }}
      </a>
      <span v-if="props.plugin.version" class="plugin-header__version">
        {{ words.pluginVersion(props.plugin.version) }}
      </span>
      <code class="plugin-header__id">{{ props.plugin.id }}</code>
    </div>
    <p v-if="props.plugin.description" class="plugin-header__description">
      {{ props.plugin.description }}
    </p>
  </div>
</template>

<style scoped>
.plugin-header {
  --glyph-size: 2rem;
  display: grid;
  grid-template-columns: var(--glyph-size) minmax(0, 1fr);
  gap: 0.375rem 1rem;
  align-items: baseline;
}

.plugin-header__glyph {
  grid-row: span 2;
  align-self: start;
  inline-size: var(--glyph-size);
  block-size: var(--glyph-size);
  color: var(--numen-hushed);
}

.plugin-header__heading {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0.25rem 0.75rem;
  min-inline-size: 0;
}

.plugin-header__title {
  margin: 0;
  color: var(--numen-ink);
  font-size: var(--numen-text-3);
  font-weight: 600;
  line-height: 1.3;
}

.plugin-header__version,
.plugin-header__id {
  color: var(--numen-hushed);
  font-size: var(--numen-text-1);
  overflow-wrap: anywhere;
}

.plugin-header__version {
  font-variant-numeric: tabular-nums;
}

.plugin-header__id {
  font-family: var(--numen-font-mono);
}

.plugin-header__badge {
  display: inline-flex;
  align-items: center;
  padding: 0.0625rem 0.4375rem;
  border: 1px solid var(--numen-border);
  border-radius: 999px;
  font-size: var(--numen-text-0, 0.75rem);
  font-weight: 600;
  line-height: 1.4;
  text-decoration: none;
  white-space: nowrap;
}

.plugin-header__badge--official {
  color: var(--numen-accent);
  border-color: color-mix(in srgb, var(--numen-accent) 32%, var(--numen-border));
  background: color-mix(in srgb, var(--numen-accent) 10%, transparent);
}

.plugin-header__badge--verified {
  color: var(--numen-good-fg, #1f7a4c);
  border-color: color-mix(in srgb, var(--numen-good-fg, #1f7a4c) 32%, var(--numen-border));
  background: color-mix(in srgb, var(--numen-good-fg, #1f7a4c) 10%, transparent);
}

a.plugin-header__badge--verified:hover {
  text-decoration: underline;
}

.plugin-header__description {
  grid-column: 2;
  margin: 0;
  color: var(--numen-hushed);
}

.plugin-header__description {
  max-inline-size: 34rem;
}
</style>
