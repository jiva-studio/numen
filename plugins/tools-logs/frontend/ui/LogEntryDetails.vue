<script setup lang="ts">
/**
 * Expanded property list of a log entry.
 */
import type { FormattedProperty } from '../types'
import LogCodeBlock from './LogCodeBlock.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  properties: readonly FormattedProperty[]
}>()
</script>

<template>
  <dl class="log-row__props">
    <div
      v-for="prop in properties"
      :key="prop.key"
      class="log-row__prop"
      :class="`log-row__prop--${prop.kind}`"
    >
      <dt class="log-row__prop-key">{{ prop.key }}</dt>
      <dd class="log-row__prop-value">
        <LogCodeBlock
          v-if="(prop.kind === 'sql' || prop.kind === 'json') && prop.tokens"
          :tokens="prop.tokens"
        />
        <span v-else class="log-row__scalar">{{ prop.display }}</span>
      </dd>
    </div>
  </dl>
</template>
