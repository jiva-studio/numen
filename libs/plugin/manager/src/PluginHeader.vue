<script setup lang="ts">
/**
 * The header of a plugin page: the category icon, the name with its marks, version and id, and the
 * description. The enabled switch is in the heading of the page.
 */
import { computed } from 'vue'
import { getCategoryIcon } from './categoryIcons'
import { getPluginCategory } from './filter'
import PluginMarks from './PluginMarks.vue'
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
const auditStatus = computed(() => props.plugin.auditStatus ?? null)
const revocationReason = computed(() => props.plugin.revocationReason || null)
const hasMarks = computed(
  () =>
    isOfficial.value ||
    Boolean(provenance.value?.commitUrl) ||
    revocationReason.value !== null ||
    auditStatus.value === 'fail',
)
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
      <PluginMarks
        v-if="hasMarks"
        :is-official="isOfficial"
        :provenance="provenance"
        :audit-status="auditStatus"
        :revocation-reason="revocationReason"
      />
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
  font-size: var(--numen-title-size);
  font-weight: 600;
  line-height: var(--numen-line-height);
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

.plugin-header__description {
  grid-column: 2;
  margin: 0;
  color: var(--numen-hushed);
  max-inline-size: 34rem;
}
</style>
