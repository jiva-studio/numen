<script setup lang="ts">
import { computed, ref } from 'vue'
import { IslandCard } from '@numen/ui'
import { PluginSearch, SettingsPage } from '@numen/plugin-manager'
import { t } from '@/shared/lib/t'
import type { ShortcutSettings } from '../../model/createShortcutSettings'
import { filterShortcuts } from '../../lib/shortcutDisplay'
import ShortcutRows from './ShortcutRows.vue'
import ShortcutDialog from '../ShortcutDialog/ShortcutDialog.vue'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{ settings: ShortcutSettings }>()
const emit = defineEmits<{ (e: 'back'): void }>()

/* --------------------------------- State ---------------------------------- */
const query = ref('')
const selectedId = ref('')
const selected = computed(() =>
  props.settings.rows.value.find((one) => one.id === selectedId.value),
)
const visible = computed(() =>
  filterShortcuts(props.settings.rows.value, query.value, props.settings.isMac.value),
)

/* -------------------------------- Handlers -------------------------------- */
function onEdit(id: string): void {
  selectedId.value = id
}

function onClose(): void {
  selectedId.value = ''
}
</script>

<template>
  <SettingsPage :path="[t('common.settings'), t('shortcuts.title')]" @open="emit('back')">
    <template #actions>
      <PluginSearch
        v-model="query"
        :label="t('shortcuts.search')"
        :placeholder="t('shortcuts.placeholder')"
      />
    </template>
    <IslandCard :title="t('shortcuts.commands')">
      <template #aside>
        <span v-if="visible.length" class="shortcuts__heading">{{ t('shortcuts.keys') }}</span>
      </template>
      <ShortcutRows :rows="visible" @edit="onEdit" />
    </IslandCard>
  </SettingsPage>
  <ShortcutDialog v-if="selected" :entry="selected" :settings="props.settings" @close="onClose" />
</template>

<style scoped>
.shortcuts__heading {
  color: var(--numen-ink);
  font-weight: var(--numen-weight-semibold);
}
</style>
