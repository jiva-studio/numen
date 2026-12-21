<script setup lang="ts">
/**
 * A row of a settings group that holds a value: its name, a quieter line under it, and the value at its end. A row
 * that opens what changes the value is a button with a chevron; a row that only shows it is not. A value in a fixed-width face is a code, such as a fingerprint.
 * `code` is a whole code under the name, in the fixed-width face and in the lines it is given.
 */
import { ChevronRight } from '@lucide/vue'

/* --------------------------------- Props ---------------------------------- */
withDefaults(
  defineProps<{
    title: string
    detail?: string
    code?: string
    value?: string
    isStatic?: boolean
    isMono?: boolean
  }>(),
  { detail: '', code: '', value: '', isStatic: false, isMono: false },
)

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
      <span v-if="detail" class="value-row__detail">{{ detail }}</span>
      <span v-if="code" class="value-row__code">{{ code }}</span>
    </span>
    <span v-if="value" class="value-row__value" :class="{ 'value-row__value--mono': isMono }">{{ value }}</span>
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

.value-row__code {
  display: block;
  margin-block-start: 0.25rem;
  color: var(--numen-hushed);
  font-family: var(--numen-font-mono);
  font-size: var(--numen-text-2);
  letter-spacing: var(--numen-tracking-code);
  white-space: pre;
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
