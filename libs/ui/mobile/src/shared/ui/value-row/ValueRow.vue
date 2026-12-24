<script setup lang="ts">
/**
 * A row of a settings group that holds a value: its name, a quieter line under it, and the value at its end. A row
 * that opens what changes the value is a button with a chevron; a row that only shows it is not. A value in a fixed-width face is a code, such as a fingerprint.
 * With `valueDetail` the end of the row has two lines as its start does: the value, and a quieter line under it.
 * A line longer than the row is cut, unless `isDetailWrapped` gives the quieter one as many lines as it needs.
 */
import { ChevronRight } from '@lucide/vue'
import type { ValueRowProps } from './ValueRow.types'

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<ValueRowProps>(), {
  detail: '',
  value: '',
  valueDetail: '',
  isStatic: false,
  isMono: false,
  isDetailWrapped: false,
})

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [] }>()
</script>

<template>
  <component
    :is="isStatic ? 'div' : 'button'"
    :type="isStatic ? undefined : 'button'"
    class="numen settings-row-numen value-row"
    @click="isStatic || emit('open')"
  >
    <span class="value-row__text">
      <span class="value-row__title">{{ title }}</span>
      <span
        v-if="detail"
        class="value-row__detail"
        :class="{ 'value-row__detail--wrapped': isDetailWrapped }"
        >{{ detail }}</span
      >
    </span>
    <span v-if="value && valueDetail" class="value-row__end">
      <span class="value-row__title">{{ value }}</span>
      <span class="value-row__detail">{{ valueDetail }}</span>
    </span>
    <span v-else-if="value" class="value-row__value" :class="{ 'value-row__value--mono': isMono }">{{ value }}</span>
    <ChevronRight v-if="!isStatic" class="value-row__chevron" :size="18" aria-hidden="true" />
  </component>
</template>

<style scoped>
.value-row__text {
  flex: 1;
  min-inline-size: 0;
}

.value-row__title,
.value-row__detail {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.value-row__detail {
  margin-block-start: 0.125rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.value-row__detail--wrapped {
  text-wrap: pretty;
  white-space: normal;
}

.value-row__end {
  flex: none;
  max-inline-size: 40%;
  text-align: end;
}

.value-row__value--mono {
  font-family: var(--numen-font-mono);
}

.value-row__value {
  flex: none;
  max-inline-size: 40%;
  overflow: hidden;
  color: var(--numen-hushed);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.value-row__chevron {
  flex: none;
  margin-inline-start: -0.25rem;
  color: var(--numen-hushed);
}
</style>
