<script setup lang="ts">
/**
 * The home of the settings: a card for each plugin with a health item (its failed start first, else
 * its worst item), a card of the six pages of the application, and a card of the plugins that match
 * the query. A query hides the card of the pages.
 */
import { computed } from 'vue'
import { ChevronRight, Search, Star, TriangleAlert } from '@lucide/vue'
import { EmptyBlock, IslandCard } from '@numen/ui'
import NavigationRow from './NavigationRow.vue'
import PluginRow from './PluginRow.vue'
import { getFilteredPluginItems, parsePluginQuery, type PluginFilterContext } from './filter'
import type { PluginHealth } from './pluginInfo'
import type { ManagedPlugin } from './plugins'
import { getStartItem, getWorstItem } from './state'
import { PLUGIN_WORDS as words } from './words'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{
  plugins: readonly ManagedPlugin[]
  enabled: Readonly<Record<string, boolean>>
  health?: Readonly<Record<string, readonly PluginHealth[]>>
  /** The names of the paid products, drawn as marks on the row of the page "Identity and licenses". */
  paidProducts?: readonly string[]
  query: string
}>()

const emit = defineEmits<{
  (e: 'select-plugin', pluginId: string): void
  (e: 'toggle-enabled', pluginId: string, isEnabled: boolean): void
}>()

/* --------------------------------- State ---------------------------------- */
const filterContext: PluginFilterContext = { isEnabled: isPluginEnabled }
const searchQuery = computed(() => props.query.trim())
const parsedQuery = computed(() => parsePluginQuery(props.query))
const filteredPlugins = computed(() =>
  getFilteredPluginItems(props.plugins, parsedQuery.value, filterContext),
)
const troubledPlugins = computed(() =>
  props.plugins.flatMap((plugin) => {
    const health = props.health?.[plugin.id] ?? []
    const item = getStartItem(health) ?? getWorstItem(health)
    return item ? [{ plugin, item }] : []
  }),
)
const paidProducts = computed(() => props.paidProducts ?? [])
const PAGES = [
  { page: 'system', name: words.systemSettings, detail: words.systemSettingsDetail },
  { page: 'appearance', name: words.appearanceSettings, detail: words.appearanceSettingsDetail },
  { page: 'editor', name: words.editorSettings, detail: words.editorSettingsDetail },
  { page: 'search', name: words.searchSettings, detail: words.searchSettingsDetail },
  { page: 'connections', name: words.connections, detail: words.connectionsDetail },
  { page: 'identity', name: words.identityAndLicenses, detail: words.identityAndLicensesDetail },
]

/* -------------------------------- Handlers -------------------------------- */
function onSelectPlugin(pluginId: string): void {
  emit('select-plugin', pluginId)
}

function onTogglePlugin(pluginId: string, isEnabled: boolean): void {
  emit('toggle-enabled', pluginId, isEnabled)
}

/* -------------------------------- Helpers --------------------------------- */
function isPluginEnabled(pluginId: string): boolean {
  return props.enabled[pluginId] ?? true
}

function getReasonId(pluginId: string): string {
  return `plugins-list-stopped-${pluginId.replaceAll('.', '-')}`
}
</script>

<template>
  <div class="plugins-list">
    <button
      v-for="{ plugin, item } in troubledPlugins"
      :key="`health-${plugin.id}`"
      type="button"
      class="settings-card plugins-list__alarm"
      :class="`plugins-list__alarm--${item.severity}`"
      :aria-label="plugin.name"
      :aria-describedby="getReasonId(plugin.id)"
      @click="onSelectPlugin(plugin.id)"
    >
      <TriangleAlert class="plugins-list__alarm-icon" :size="20" aria-hidden="true" />
      <span class="plugins-list__alarm-text">
        <span class="plugins-list__alarm-name">{{ plugin.name }}</span>
        <span :id="getReasonId(plugin.id)">{{ item.text }}</span>
      </span>
      <ChevronRight class="plugins-list__chevron" :size="16" aria-hidden="true" />
    </button>

    <IslandCard v-if="searchQuery === ''" :title="words.application">
      <div class="plugins-list__rows">
        <NavigationRow
          v-for="page in PAGES"
          :key="page.page"
          :name="page.name"
          :detail="page.detail"
          @select="onSelectPlugin(page.page)"
        >
          <template v-if="page.page === 'identity' && paidProducts.length > 0" #trail>
            <span v-for="name in paidProducts" :key="name" class="plugins-list__paid">
              <Star :size="11" :stroke-width="2.25" aria-hidden="true" />
              {{ name }}
            </span>
          </template>
        </NavigationRow>
      </div>
    </IslandCard>

    <IslandCard v-if="filteredPlugins.length > 0" :title="words.plugins">
      <div class="plugins-list__rows">
        <PluginRow
          v-for="item in filteredPlugins"
          :key="item.plugin.id"
          :plugin="item.plugin"
          :is-enabled="isPluginEnabled(item.plugin.id)"
          :health="props.health?.[item.plugin.id] ?? []"
          @select-plugin="onSelectPlugin(item.plugin.id)"
          @toggle-enabled="(isEnabled) => onTogglePlugin(item.plugin.id, isEnabled)"
        />
      </div>
    </IslandCard>

    <p v-if="props.plugins.length === 0" class="plugins-list__empty">{{ words.noPlugins }}</p>
    <div v-else-if="filteredPlugins.length === 0" class="settings-card">
      <EmptyBlock
        :icon="Search"
        :title="words.noPluginsMatch(searchQuery)"
        :text="words.noPluginsHint"
      />
    </div>
  </div>
</template>

<style scoped>
.plugins-list {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.plugins-list__rows {
  display: flex;
  flex-direction: column;
  margin: calc(-1 * var(--numen-card-inset)) calc(-1 * var(--numen-card-pad));
}

.plugins-list__paid {
  display: inline-flex;
  gap: 0.3rem;
  align-items: center;
  padding: 0.125rem 0.5rem;
  border-radius: var(--numen-radius-tight);
  background-color: color-mix(in oklab, var(--numen-accent) 16%, transparent);
  color: var(--numen-accent);
  font-size: var(--numen-text-1);
  font-weight: 600;
  white-space: nowrap;
}

.plugins-list__alarm {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  inline-size: 100%;
  padding: var(--settings-card-pad);
  color: var(--numen-ink);
  font-family: inherit;
  font-size: var(--numen-text-2);
  text-align: start;
  cursor: pointer;
  transition: background-color var(--numen-motion-hover) ease;
}

.plugins-list__alarm:hover {
  background-color: var(--settings-hover-bg);
}

.plugins-list__alarm:focus-visible {
  outline: none;
}

.plugins-list__alarm--warning .plugins-list__alarm-icon {
  color: var(--numen-caution-fg);
}

.plugins-list__alarm-icon {
  flex: none;
  color: var(--numen-alarm);
}

.plugins-list__alarm-text {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-inline-size: 0;
  color: var(--numen-hushed);
}

.plugins-list__alarm-name {
  color: var(--numen-ink);
  font-weight: 500;
}

.plugins-list__chevron {
  flex: none;
  color: var(--numen-hushed);
}

.plugins-list__empty {
  margin: 0;
  padding-block: var(--numen-gutter);
  color: var(--numen-hushed);
}
</style>
