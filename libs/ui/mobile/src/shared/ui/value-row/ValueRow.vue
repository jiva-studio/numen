<script setup lang="ts">
/**
 * A row of a settings group that holds a value: its name, a quieter line under it, and the value at its end. A row
 * that acts is a button; a row that only shows its value is not. A row that opens a page (`isPage`) ends in a
 * chevron, and so that the values of a group stand at one edge, every other value row of a group that has one keeps
 * the chevron's room empty. A value in a fixed-width face is a code, such as a fingerprint.
 */
import { ChevronRight } from '@lucide/vue'

/* --------------------------------- Props ---------------------------------- */
withDefaults(
  defineProps<{
    title: string
    detail?: string
    value?: string
    isStatic?: boolean
    isPage?: boolean
    isMono?: boolean
  }>(),
  { detail: '', value: '', isStatic: false, isPage: false, isMono: false },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [] }>()
</script>

<template>
  <component
    :is="isStatic ? 'div' : 'button'"
    :type="isStatic ? undefined : 'button'"
    class="numen settings-row-numen value-row"
    :class="{ 'value-row--page': isPage && !isStatic }"
    @click="isStatic || emit('open')"
  >
    <span class="value-row__text">
      <span class="value-row__title">{{ title }}</span>
      <span v-if="detail" class="value-row__detail">{{ detail }}</span>
    </span>
    <span v-if="value" class="value-row__value" :class="{ 'value-row__value--mono': isMono }">{{
      value
    }}</span>
    <ChevronRight
      class="value-row__chevron"
      :class="{ 'value-row__chevron--room': !isPage || isStatic }"
      :size="18"
      aria-hidden="true"
    />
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

/* A row that opens no page draws no chevron; in a group where another row opens one, it keeps the chevron's room. */
.value-row__chevron--room {
  display: none;
}

:global(:has(> .value-row--page) > .value-row .value-row__chevron--room) {
  display: block;
  visibility: hidden;
}
</style>
