<script setup lang="ts">
/**
 * A row of a settings group that is on or off: an icon when it has one, its name, a quieter line under it, and the
 * switch at its end.
 */
import { useId, type Component } from 'vue'
import { Switch } from '@numen/ui'

/* --------------------------------- Props ---------------------------------- */
withDefaults(
  defineProps<{ title: string; icon?: Component; detail?: string; isBusy?: boolean; isDisabled?: boolean }>(),
  { detail: '', isBusy: false, isDisabled: false },
)

const isOn = defineModel<boolean>({ default: false })

/* --------------------------------- State ---------------------------------- */
const titleId = useId()
</script>

<template>
  <label class="numen settings-row-numen switch-row">
    <component :is="icon" v-if="icon" class="switch-row__icon" :size="20" aria-hidden="true" />
    <span class="switch-row__text">
      <span :id="titleId" class="switch-row__title">{{ title }}</span>
      <span v-if="detail" class="switch-row__detail">{{ detail }}</span>
    </span>
    <Switch v-model="isOn" :is-busy="isBusy" :is-disabled="isDisabled" :aria-labelledby="titleId" />
  </label>
</template>

<style scoped>
.switch-row {
  cursor: pointer;
}

.switch-row__icon {
  flex: none;
  color: var(--numen-accent);
}

.switch-row__text {
  flex: 1;
  min-inline-size: 0;
}

.switch-row__title,
.switch-row__detail {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.switch-row__detail {
  margin-block-start: 0.125rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}
</style>
