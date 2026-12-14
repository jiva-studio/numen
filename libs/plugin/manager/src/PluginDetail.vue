<script setup lang="ts">
/**
 * The page of one plugin: the heading with the path Settings and the plugin and with
 * the enabled switch or the install button, the header, the reason a revoked version is not run
 * (its switch is off and locked and it offers no install), the failure of a suspended
 * plugin or the bar of its worst health item, then the tabs Settings (only where the plugin has settings, then the tab the page opens on), Slots (only where views are placed in its slots), About,
 * Contributes, Quality (only where the registry reports checks, tests or dependencies of the plugin), Code audit, Data and Version history (only where the registry lists releases of the plugin); the tabs the plugin contributes follow Settings and their panels are the `tab` slot. The application draws the card or the islands of the settings in the `settings` slot and the sections under them in `sections`;
 * Data is there only while the plugin keeps files in the vault or their deletion failed.
 */
import { computed, ref, watch, type VNode } from 'vue'
import { Button, Prose, Switch } from '@numen/ui'
import PluginAudit from './PluginAudit.vue'
import PluginContributions from './PluginContributions.vue'
import { listContributionSections } from './contributions'
import PluginData from './PluginData.vue'
import type { PluginDetailProps } from './PluginDetail.types'
import PluginHeader from './PluginHeader.vue'
import PluginNotice from './PluginNotice.vue'
import PluginQuality from './PluginQuality.vue'
import PluginVersions from './PluginVersions.vue'
import PluginTabs from './PluginTabs.vue'
import { isInstalled, isRevoked } from './plugins'
import { hasQualityReport } from './quality'
import SettingsPage from './SettingsPage.vue'
import { getReadmeText } from './readme'
import { getStartItem, getWorstItem, hasConnectionSettings } from './state'
import {
  getFirstPluginTab,
  getPanelElementId,
  getPluginTabs,
  getTabElementId,
  isContributedTab,
} from './tabs'
import { PLUGIN_WORDS as words } from './words'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<PluginDetailProps>()

const emit = defineEmits<{
  (e: 'back'): void
  (e: 'toggle-enabled', isEnabled: boolean): void
  (e: 'retry'): void
  (e: 'install'): void
  (e: 'delete-data'): void
  (e: 'run-action', key: string): void
}>()

defineSlots<{
  /** The settings of the plugin, drawn by the application. */
  settings?(): VNode[]
  /** The panel of a tab the plugin contributes, drawn by the application. */
  tab?(props: { id: string }): VNode[]
  /** The islands of the Slots tab, drawn by the application. */
  slots?(): VNode[]
  /** Sections of the settings tab under the card of the settings, drawn by the application. */
  sections?(): VNode[]
}>()

/* --------------------------------- State ---------------------------------- */
const isRevokedVersion = computed(() => isRevoked(props.plugin))
const startItem = computed(() => getStartItem(props.health ?? []))
const worstItem = computed(() => getWorstItem(props.health ?? []))
const path = computed(() => [words.settings, props.plugin.name])
const hasConnections = computed(() => hasConnectionSettings(props.plugin.info))
const contributionSections = computed(() =>
  listContributionSections(
    props.plugin.info,
    props.plugin.slotPlaces ?? {},
    props.plugin.report ?? null,
  ),
)
const readmeText = computed(() => getReadmeText(props.readme?.text ?? ''))
const hasSettingsTab = computed(() => props.hasSettings || hasConnections.value)
const tabs = computed(() =>
  getPluginTabs({
    hasSettings: hasSettingsTab.value,
    hasSlots: props.hasSlots === true,
    hasData: props.dataFileCount > 0 || props.problem !== '',
    hasQuality: hasQualityReport(props.plugin.report),
    hasReleases: (props.plugin.report?.releases.length ?? 0) > 0,
    contributed: props.contributedTabs ?? [],
  }),
)
const activeTab = ref(getFirstPluginTab(hasSettingsTab.value))
const isContributed = computed(() => isContributedTab(props.contributedTabs ?? [], activeTab.value))
const idBase = computed(() => `plugin-${props.plugin.id.replaceAll('.', '-')}`)

/* --------------------------------- Hooks ---------------------------------- */
watch(tabs, (now) => {
  if (!now.some((one) => one.id === activeTab.value))
    activeTab.value = getFirstPluginTab(hasSettingsTab.value)
})

watch(
  () => props.plugin.id,
  () => {
    activeTab.value = getFirstPluginTab(hasSettingsTab.value)
  },
)

/* -------------------------------- Handlers -------------------------------- */
function onOpen(): void {
  emit('back')
}

function onToggleEnabled(isEnabled: boolean): void {
  emit('toggle-enabled', isEnabled)
}

function onRetry(): void {
  emit('retry')
}

function onInstall(): void {
  emit('install')
}

function onDeleteData(): void {
  emit('delete-data')
}

function onRunAction(key: string): void {
  emit('run-action', key)
}
</script>

<template>
  <SettingsPage class="plugin-detail" :path="path" @open="onOpen">
    <template #actions>
      <template v-if="isInstalled(props.plugin)">
        <span class="plugin-detail__enabled">{{ words.pluginEnabled }}</span>
        <Switch
          :model-value="props.isEnabled && !isRevokedVersion"
          :is-disabled="isRevokedVersion"
          :is-busy="props.isPending ?? false"
          :aria-label="words.pluginSwitch(props.plugin.name)"
          @update:model-value="onToggleEnabled"
        />
      </template>
      <Button v-else-if="props.canInstall && !isRevokedVersion" size="small" @click="onInstall">
        {{ words.pluginInstall }}
      </Button>
    </template>
    <PluginHeader :plugin="props.plugin" />

    <p v-if="isRevokedVersion" role="alert" class="plugin-detail__revoked">
      {{ words.pluginRevoked(props.plugin.version, props.plugin.revocationReason ?? '') }}
    </p>

    <PluginNotice
      v-if="startItem"
      :item="startItem"
      :action-label="words.pluginRetry"
      @run-action="onRetry"
    />
    <PluginNotice
      v-else-if="worstItem"
      :item="worstItem"
      :action-label="worstItem.actionLabel"
      @run-action="onRunAction(worstItem.key)"
    />

    <PluginTabs v-model="activeTab" :tabs="tabs" :label="words.pluginSections" :id-base="idBase" />

    <div
      :id="getPanelElementId(idBase, activeTab)"
      class="plugin-detail__panel"
      role="tabpanel"
      :aria-labelledby="getTabElementId(idBase, activeTab)"
    >
      <slot v-if="activeTab === 'settings' && props.hasSettings" name="settings" />
      <slot v-if="activeTab === 'settings'" name="sections" />
      <slot v-if="activeTab === 'slots'" name="slots" />
      <slot v-if="isContributed" name="tab" :id="activeTab" />

      <div v-if="activeTab === 'about' && readmeText" class="settings-card plugin-detail__readme">
        <Prose :text="readmeText" :file-root="props.readme?.fileRoot" />
      </div>
      <p v-else-if="activeTab === 'about'" class="plugin-detail__nothing">
        {{ props.plugin.description }}
      </p>

      <PluginContributions
        v-if="activeTab === 'contributions' && contributionSections.length > 0"
        :sections="contributionSections"
        :is-apple="props.isApple ?? false"
      />
      <p v-else-if="activeTab === 'contributions'" class="plugin-detail__nothing">
        {{ words.noContributions }}
      </p>

      <PluginQuality
        v-if="activeTab === 'quality' && props.plugin.report"
        :report="props.plugin.report"
        :provenance="props.plugin.provenance ?? null"
      />

      <PluginAudit
        v-if="activeTab === 'audit'"
        :audits="props.plugin.audits ?? []"
        :is-unavailable="props.plugin.isAuditUnavailable ?? false"
        :version="props.plugin.version"
      />

      <PluginData
        v-if="activeTab === 'data'"
        :plugin-id="props.plugin.id"
        :plugin-name="props.plugin.name"
        :file-count="props.dataFileCount"
        :problem="props.problem"
        @delete-data="onDeleteData"
      />

      <PluginVersions
        v-if="activeTab === 'versions'"
        :releases="props.plugin.report?.releases ?? []"
        :audits="props.plugin.audits ?? []"
        :installed-version="props.plugin.info?.version ?? null"
      />
    </div>
  </SettingsPage>
</template>

<style scoped>
/* No text of the page is selectable, the README included, which sets its own selection; a field
   and an editable region keep theirs. */
.plugin-detail,
.plugin-detail :deep(:not(input, textarea, [contenteditable], [contenteditable] *)) {
  user-select: none;
  -webkit-user-select: none;
}

.plugin-detail__revoked {
  margin: 0;
  color: var(--numen-alarm);
  font-size: var(--numen-text-2);
}

.plugin-detail__enabled {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.plugin-detail__panel {
  display: flex;
  flex-direction: column;
  gap: 1.25rem;
}

.plugin-detail__nothing {
  margin: 0;
  padding-inline: var(--settings-card-pad);
  color: var(--numen-hushed);
}

.plugin-detail__readme {
  padding: var(--settings-card-pad);
}

/* The README is set in the type of the settings page around it; a heading is the heading of a group
   of settings and code keeps only its face. */
.plugin-detail__readme :deep(.prose),
.plugin-detail__readme :deep(.prose *) {
  color: inherit;
  font: inherit;
}

.plugin-detail__readme :deep(.prose :where(h1, h2, h3, h4, h5, h6)) {
  margin-block: 1rem var(--settings-near);
  font-weight: 600;
}

.plugin-detail__readme :deep(.prose :where(p, ul, ol, pre, blockquote, table)) {
  margin-block: var(--settings-near);
}

.plugin-detail__readme :deep(.prose :where(ul, ol)) {
  padding-inline-start: 1.25rem;
}

.plugin-detail__readme :deep(.prose :where(li)) {
  margin-block: 0.125em;
  padding-inline-start: 0;
}

.plugin-detail__readme :deep(.prose :where(blockquote)) {
  quotes: none;
}

.plugin-detail__readme :deep(.prose :where(mark)) {
  background: none;
}

.plugin-detail__readme :deep(.prose :where(code, kbd, samp, pre)) {
  font-family: var(--numen-font-mono);
}

.plugin-detail__readme :deep(.prose :where(:not(pre) > code, kbd)) {
  padding: 0;
  border: none;
  background: none;
  box-shadow: none;
}

.plugin-detail__readme :deep(.prose > :first-child) {
  margin-block-start: 0;
}

.plugin-detail__readme :deep(.prose > :last-child) {
  margin-block-end: 0;
}
</style>
