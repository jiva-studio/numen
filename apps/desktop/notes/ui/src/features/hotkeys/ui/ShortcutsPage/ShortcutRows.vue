<script setup lang="ts">
import { KeyCap } from '@numen/ui'
import { t } from '@/shared/lib/t'
import type { ShortcutDisplay } from '../../lib/shortcutDisplay'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{ rows: readonly ShortcutDisplay[] }>()
const emit = defineEmits<{ (e: 'edit', id: string): void }>()
</script>

<template>
  <div class="shortcuts__rows">
    <button
      v-for="row in props.rows"
      :key="row.id"
      class="shortcuts__row"
      type="button"
      @click="emit('edit', row.id)"
    >
      <span class="shortcuts__title">
        {{ row.title }}
        <span class="shortcuts__detail">{{ row.owner }}</span>
      </span>
      <span class="shortcuts__keys">
        <KeyCap v-for="{ key, cap } in row.caps" :key="key" :keys="cap" />
      </span>
    </button>
    <div v-if="!props.rows.length" class="shortcuts__row">
      <span class="shortcuts__title">
        {{ t('shortcuts.empty') }}
        <span class="shortcuts__detail">{{ t('shortcuts.emptyHint') }}</span>
      </span>
    </div>
  </div>
</template>

<style scoped>
.shortcuts__rows {
  margin: calc(-1 * var(--numen-card-inset)) calc(-1 * var(--numen-card-pad));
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
