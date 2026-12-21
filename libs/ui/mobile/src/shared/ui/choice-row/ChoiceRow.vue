<script setup lang="ts">
/**
 * One choice of a setting as a row: its name, a quieter line under it, and on the current one a ground and a check.
 * A tap chooses it; a disabled one cannot be chosen.
 * The `lead` slot is drawn before the name.
 */
import { Check } from '@lucide/vue'

/* --------------------------------- Props ---------------------------------- */
withDefaults(
  defineProps<{ title: string; detail?: string; isCurrent?: boolean; isDisabled?: boolean }>(),
  { detail: '', isCurrent: false, isDisabled: false },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ choose: [] }>()
</script>

<template>
  <button
    type="button"
    class="numen settings-row-numen choice-row"
    :class="{ 'choice-row--current': isCurrent }"
    :aria-current="isCurrent ? 'true' : undefined"
    :disabled="isDisabled"
    @click="emit('choose')"
  >
    <slot name="lead" />
    <span class="choice-row__text">
      <span class="choice-row__title">{{ title }}</span>
      <span v-if="detail" class="choice-row__detail">{{ detail }}</span>
    </span>
    <Check v-if="isCurrent" class="choice-row__check" :size="20" aria-hidden="true" />
  </button>
</template>

<style scoped>
.choice-row--current,
.choice-row--current:active {
  background: var(--numen-selection);
}

.choice-row__text {
  flex: 1;
  min-inline-size: 0;
}

.choice-row__title,
.choice-row__detail {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.choice-row__detail {
  margin-block-start: 0.125rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.choice-row__check {
  flex: none;
  color: var(--numen-accent);
}
</style>
