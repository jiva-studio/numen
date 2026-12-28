<script setup lang="ts">
/**
 * One plugin process row inside the plugin stats popover.
 */
import { ChevronIcon, WarningIcon } from '../model/icons'
import type { Row } from '../lib/row'
import { t } from '../lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  row: Row
  isExpanded: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'toggle', id: string): void
  (event: 'enter-row', payload: { event: Event; id: string }): void
  (event: 'enter-countdown', payload: { event: Event; id: string }): void
  (event: 'leave'): void
}>()

/* -------------------------------- Handlers -------------------------------- */
function onToggle() {
  emit('toggle', props.row.id)
}

function onEnterRow(event: Event) {
  emit('enter-row', { event, id: props.row.id })
}

function onEnterCountdown(event: Event) {
  emit('enter-countdown', { event, id: props.row.id })
}

function onLeave() {
  emit('leave')
}
</script>

<template>
  <li
    class="plugin-popover__plugin"
    :aria-label="row.name"
    :aria-expanded="isExpanded"
    tabindex="0"
    @mouseenter="onEnterRow"
    @mouseleave="onLeave"
    @focus="onEnterRow"
    @blur="onLeave"
    @click="onToggle"
    @keydown.enter.space.prevent="onToggle"
  >
    <span
      class="plugin-popover__status"
      :class="{ 'plugin-popover__status--in-use': row.isInUse }"
      role="img"
      :aria-label="row.status"
    ></span>
    <span class="plugin-popover__name-cell">
      <span class="plugin-popover__name">{{ row.name }}</span>
      <span v-if="row.isInCore" class="plugin-popover__tag">
        {{ t('plugin.inCore') }}
      </span>
      <span
        v-if="row.healthText"
        class="plugin-popover__health"
        :class="`plugin-popover__health--${row.health}`"
        role="img"
        :aria-label="t(`health.${row.health}`)"
      >
        <WarningIcon class="plugin-popover__health-icon" />
      </span>
    </span>
    <span class="plugin-popover__countdown" @mouseenter="onEnterCountdown" @mouseleave="onLeave">
      {{ row.countdown }}
    </span>
    <ChevronIcon class="plugin-popover__chevron" aria-hidden="true" />
    <dl v-if="isExpanded" class="plugin-popover__holders">
      <template v-if="row.healthText">
        <dt class="plugin-popover__holders-term">{{ t(`health.${row.health}`) }}</dt>
        <dd
          class="plugin-popover__holders-value"
          :class="`plugin-popover__health-text--${row.health}`"
        >
          {{ row.healthText }}
        </dd>
      </template>
      <dt class="plugin-popover__holders-term">{{ t('plugin.startedBy') }}</dt>
      <dd class="plugin-popover__holders-value">{{ row.startedBy }}</dd>
      <dt class="plugin-popover__holders-term">{{ t('plugin.heldBy') }}</dt>
      <dd v-if="row.holders.length === 0" class="plugin-popover__holders-value">
        {{ t('plugin.notHeld') }}
      </dd>
      <dd v-for="(holder, index) in row.holders" :key="index" class="plugin-popover__holders-value">
        {{ holder }}
      </dd>
    </dl>
  </li>
</template>
