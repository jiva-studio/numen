<script setup lang="ts">
/**
 * One row of a section of the Contributes tab: its text, a link where the row has an address, with the
 * lines under it (a note, its id or target), and its shortcut.
 */
import { KeyCap } from '@numen/ui'
import type { ContributionRow } from './contributions'
import { parseKeystroke } from './keystroke'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  row: ContributionRow
  isApple: boolean
}>()
</script>

<template>
  <li class="plugin-contribution">
    <span class="plugin-contribution__label">
      <a
        v-if="props.row.href"
        class="plugin-contribution__text plugin-contribution__link"
        :href="props.row.href"
        target="_blank"
        rel="noopener"
      >
        {{ props.row.text }}
      </a>
      <span v-else class="plugin-contribution__text">{{ props.row.text }}</span>
      <span v-if="props.row.note" class="plugin-contribution__note">{{ props.row.note }}</span>
      <code v-if="props.row.code" class="plugin-contribution__code">{{ props.row.code }}</code>
    </span>
    <KeyCap v-if="props.row.keys" :keys="parseKeystroke(props.row.keys, props.isApple)" />
  </li>
</template>

<style scoped>
.plugin-contribution {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.25rem var(--numen-panel-gap);
  box-sizing: border-box;
  min-block-size: var(--settings-row-min);
  padding-block: var(--settings-row-pad);
  border-block-end: var(--numen-stroke) solid var(--numen-rule);
}

.plugin-contribution:last-child {
  border-block-end: none;
}

.plugin-contribution__label {
  display: flex;
  flex: 1 1 12rem;
  flex-direction: column;
  min-inline-size: 0;
}

.plugin-contribution__text {
  color: var(--numen-ink);
  overflow-wrap: anywhere;
}

.plugin-contribution__link {
  text-decoration-line: underline;
  text-underline-offset: 0.15em;
}

.plugin-contribution__note {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.plugin-contribution__code {
  color: var(--numen-hushed);
  font-family: var(--numen-font-mono);
  font-size: var(--numen-text-2);
  overflow-wrap: anywhere;
}
</style>
