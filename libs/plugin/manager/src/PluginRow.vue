<script setup lang="ts">
/**
 * One plugin of the plugin list: a navigation row with the name and the
 * description, a label when the plugin is not installed or an icon of its severity when it has an
 * error or a warning, and a context menu to enable, disable or open the plugin. A plugin whose
 * version is revoked is shown disabled and has no item to enable it.
 */
import { computed } from 'vue'
import { TriangleAlert } from '@lucide/vue'
import { Menu, useContextMenu, type MenuItem } from '@numen/ui'
import NavigationRow from './NavigationRow.vue'
import type { PluginHealth } from './pluginInfo'
import { isInstalled, isRevoked, type ManagedPlugin } from './plugins'
import { getPluginState, hasStateLabel } from './state'
import { t } from './t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  plugin: ManagedPlugin
  isEnabled: boolean
  health?: readonly PluginHealth[]
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (e: 'select-plugin'): void
  (e: 'toggle-enabled', isEnabled: boolean): void
}>()

/* --------------------------------- State ---------------------------------- */
const { anchor: menuPosition, open: onContextMenu, close: onDismissMenu } = useContextMenu()
const isEnabled = computed(() => props.isEnabled && !isRevoked(props.plugin))
const pluginState = computed(() =>
  props.plugin.info ? getPluginState(isEnabled.value, props.health) : 'available',
)
const menuItems = computed<readonly MenuItem[]>(() => [
  ...(isInstalled(props.plugin) && !isRevoked(props.plugin)
    ? [{ id: 'toggle', text: isEnabled.value ? t('plugin.disable') : t('plugin.enable') }]
    : []),
  { id: 'configure', text: t('settings.title') },
])

/* -------------------------------- Handlers -------------------------------- */
function onSelect(): void {
  emit('select-plugin')
}

function onChooseMenuItem(id: string): void {
  onDismissMenu()
  if (id === 'toggle') emit('toggle-enabled', !isEnabled.value)
  if (id === 'configure') emit('select-plugin')
}
</script>

<template>
  <NavigationRow
    :name="props.plugin.name"
    :detail="props.plugin.description"
    :label="
      pluginState === 'enabled'
        ? props.plugin.name
        : t('plugin.row', { name: props.plugin.name, state: t(`state.${pluginState}`) })
    "
    :is-dimmed="pluginState === 'disabled'"
    @select="onSelect"
    @contextmenu="onContextMenu"
  >
    <template v-if="hasStateLabel(pluginState)" #trail>
      <span
        v-if="pluginState === 'warning' || pluginState === 'error'"
        class="plugin-row__state"
        :class="`plugin-row__state--${pluginState}`"
        role="img"
        :aria-label="t(`state.${pluginState}`)"
      >
        <TriangleAlert :size="16" :stroke-width="1.75" aria-hidden="true" />
      </span>
      <span v-else class="plugin-row__state">{{ t(`state.${pluginState}`) }}</span>
    </template>
  </NavigationRow>
  <Menu
    v-if="menuPosition"
    :items="menuItems"
    :at="menuPosition"
    is-open
    :name="t('plugin.actions')"
    @choose="onChooseMenuItem"
    @dismiss="onDismissMenu"
  />
</template>

<style scoped>
.plugin-row__state {
  display: inline-flex;
  color: var(--numen-hushed);
}

.plugin-row__state--error {
  color: var(--numen-alarm);
}

.plugin-row__state--warning {
  color: var(--numen-caution-fg);
}
</style>
