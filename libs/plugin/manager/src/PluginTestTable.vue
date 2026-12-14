<script setup lang="ts">
/** The tests of a plugin as a table: a row for each measure, a column for Go and one for TypeScript. */
import type { PluginTestRow } from './quality'
import { PLUGIN_WORDS as words } from './words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  rows: readonly PluginTestRow[]
}>()
</script>

<template>
  <table class="plugin-test-table">
    <thead>
      <tr>
        <td />
        <th scope="col">{{ words.testLanguages.go }}</th>
        <th scope="col">{{ words.testLanguages.typescript }}</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="row in props.rows" :key="row.name">
        <th scope="row">{{ row.name }}</th>
        <td>{{ row.go }}</td>
        <td>{{ row.typescript }}</td>
      </tr>
    </tbody>
  </table>
</template>

<style scoped>
.plugin-test-table {
  inline-size: 100%;
  border-collapse: collapse;
  font-variant-numeric: tabular-nums;
}

.plugin-test-table :is(th, td) {
  padding-block: var(--settings-row-pad);
  text-align: end;
  font-weight: normal;
}

.plugin-test-table :is(th, td):first-child {
  text-align: start;
}

.plugin-test-table thead :is(th, td) {
  color: var(--numen-hushed);
}

.plugin-test-table tbody tr {
  border-block-start: var(--numen-stroke) solid var(--numen-rule);
}

.plugin-test-table tbody th {
  color: var(--numen-ink);
}
</style>
