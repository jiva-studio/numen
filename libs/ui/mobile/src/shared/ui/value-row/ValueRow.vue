<script setup lang="ts">
/**
 * A row of a settings group that holds a value: an icon when it has one, its name, a quieter line under it, and the value at its end. A row
 * that opens what changes the value is a button with a chevron; one of a list to choose from (`isChoice`) is a button without
 * it, and a row that only shows its value is no button. A value in a fixed-width face is a code, such as a fingerprint.
 * With `valueDetail` the end of the row has two lines as its start does: the value, and a quieter line under it.
 * A line longer than the row is cut, unless `isDetailWrapped` gives the quieter one as many lines as it needs.
 * A busy row turns a spinner in the place of its value and chevron.
 */
import { ChevronRight } from '@lucide/vue'
import { Spinner } from '@numen/ui'
import type { ValueRowProps } from './ValueRow.types'

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<ValueRowProps>(), {
  detail: '',
  value: '',
  valueDetail: '',
  isStatic: false,
  isChoice: false,
  isMono: false,
  isDetailWrapped: false,
  isBusy: false,
  busyLabel: '',
})

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [] }>()
</script>

<template>
  <component
    :is="isStatic ? 'div' : 'button'"
    :type="isStatic ? undefined : 'button'"
    class="numen settings-row-numen value-row"
    :aria-busy="isBusy || undefined"
    @click="isStatic || emit('open')"
  >
    <component :is="icon" v-if="icon" class="value-row__icon" :size="20" aria-hidden="true" />
    <span class="value-row__text">
      <span class="value-row__title">{{ title }}</span>
      <span
        v-if="detail"
        class="value-row__detail"
        :class="{ 'value-row__detail--wrapped': isDetailWrapped }"
      >
        {{ detail }}
      </span>
    </span>
    <span v-if="isBusy" class="value-row__busy" role="status" :aria-label="busyLabel">
      <Spinner class="value-row__spinner" />
    </span>
    <span v-else-if="value && valueDetail" class="value-row__end">
      <span class="value-row__title">{{ value }}</span>
      <span class="value-row__detail">{{ valueDetail }}</span>
    </span>
    <span
      v-else-if="value"
      class="value-row__value"
      :class="{ 'value-row__value--mono': isMono, 'value-row__value--wide': !detail }"
    >
      {{ value }}
    </span>
    <ChevronRight
      v-if="!isStatic && !isChoice && !isBusy"
      class="value-row__chevron"
      :size="18"
      aria-hidden="true"
    />
  </component>
</template>

<style scoped>
.value-row__icon {
  flex: none;
  color: var(--numen-accent);
}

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

/* A row of one line has no quieter line to leave room for. */
.value-row__value--wide {
  max-inline-size: 60%;
}

.value-row__busy {
  display: flex;
  flex: none;
  color: var(--numen-hushed);
}

.value-row__spinner {
  --spinner-size: 1.25rem;
  --spinner-thickness: 0.125rem;
}

.value-row__chevron {
  flex: none;
  margin-inline-start: -0.25rem;
  color: var(--numen-hushed);
}
</style>
