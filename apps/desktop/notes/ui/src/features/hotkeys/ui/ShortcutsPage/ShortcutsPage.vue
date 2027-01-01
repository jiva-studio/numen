<script setup lang="ts">
import { computed, ref } from 'vue'
import { IslandCard, KeyCap } from '@numen/ui'
import { PluginSearch, SettingsPage } from '@numen/plugin-manager'
import { t } from '@/shared/lib/t'
import type { ShortcutSettings } from '../../model/createShortcutSettings'
import { filterShortcuts, getShortcutCap } from '../../lib/shortcutDisplay'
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
  filterShortcuts(props.settings.rows.value, query.value, props.settings.isMac()),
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
      <div class="shortcuts__rows">
        <button
          v-for="row in visible"
          :key="row.id"
          class="shortcuts__row"
          type="button"
          @click="onEdit(row.id)"
        >
          <span class="shortcuts__title">
            {{ row.title }}
            <span class="shortcuts__detail">{{ row.owner }}</span>
          </span>
          <span class="shortcuts__keys">
            <KeyCap
              v-for="key in row.keys"
              :key="key"
              :keys="getShortcutCap(key, props.settings.isMac())"
            />
          </span>
        </button>
        <div v-if="!visible.length" class="shortcuts__row">
          <span class="shortcuts__title">
            {{ t('shortcuts.empty') }}
            <span class="shortcuts__detail">{{ t('shortcuts.emptyHint') }}</span>
          </span>
        </div>
      </div>
    </IslandCard>
  </SettingsPage>
  <ShortcutDialog v-if="selected" :entry="selected" :settings="props.settings" @close="onClose" />
</template>

<style scoped>
.shortcuts__rows {
  margin: calc(-1 * var(--numen-card-inset)) calc(-1 * var(--numen-card-pad));
}

.shortcuts__heading {
  color: var(--numen-ink);
  font-weight: var(--numen-weight-semibold);
}

.shortcuts__row {
  display: flex;
  align-items: center;
  inline-size: 100%;
  gap: var(--numen-card-pad);
  padding: var(--settings-row-pad) var(--numen-card-pad);
  text-align: start;
  color: inherit;
  font: inherit;
}

.shortcuts__row + .shortcuts__row {
  border-block-start: var(--numen-stroke) solid var(--numen-rule);
}

button.shortcuts__row {
  cursor: pointer;
}

button.shortcuts__row:hover {
  background-color: var(--settings-hover-bg);
}

.shortcuts__title {
  flex: 1;
  min-inline-size: 0;
  overflow-wrap: anywhere;
}

.shortcuts__detail {
  display: block;
  color: var(--numen-hushed);
  font-size: var(--numen-text-1);
}

.shortcuts__keys {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 0.25rem;
}
</style>
