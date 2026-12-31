<script setup lang="ts">
/**
 * The tile over the vaults: the plan with the used allowance and storage, or the offer to sync, which a tap opens in the
 * settings, and the button that opens the settings. It takes the alarm colour once the allowance is used up.
 */
import { CloudUpload, Settings } from '@lucide/vue'
import { t } from '@/shared/lib/t'
import type { AccountTile } from '../lib/accountTile'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ tile: AccountTile }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'open-settings': [section?: AccountTile['section']] }>()
</script>

<template>
  <div class="account-card" :class="{ 'account-card--used-up': tile.isUsedUp }">
    <button
      v-if="tile.section === 'account'"
      type="button"
      class="account-card__open"
      data-testid="turn-on-sync"
      @click="emit('open-settings', tile.section)"
    >
      <CloudUpload class="account-card__icon" :size="20" aria-hidden="true" />
      <span class="account-card__text">
        <span class="account-card__title">{{ tile.title }}</span>
        <span v-if="tile.detail" class="account-card__detail">{{ tile.detail }}</span>
      </span>
    </button>
    <div v-else class="account-card__summary" data-testid="account-summary">
      <span class="account-card__title">{{ tile.title }}</span>
      <span v-if="tile.detail" class="account-card__detail">{{ tile.detail }}</span>
    </div>
    <button
      type="button"
      class="account-card__settings"
      :aria-label="t('settings.title')"
      data-testid="open-settings"
      @click="emit('open-settings')"
    >
      <Settings :size="20" aria-hidden="true" />
    </button>
  </div>
</template>

<style scoped>
.account-card {
  display: flex;
  flex: none;
  align-items: center;
  padding-inline-end: 0.25rem;
  border-radius: var(--numen-radius-sheet-row);
  background: var(--numen-phone-sheet-button);
  color: var(--numen-ink);
}

.account-card--used-up {
  background: color-mix(in srgb, var(--numen-alarm) 50%, var(--numen-raised));
}

.account-card__open,
.account-card__settings {
  padding: 0;
  border: 0;
  border-radius: var(--numen-radius-sheet-row);
  background: transparent;
  color: inherit;
  font: inherit;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.account-card__open,
.account-card__summary {
  display: flex;
  flex: 1;
  min-block-size: 3.75rem;
  min-inline-size: 0;
  padding-inline: 0.75rem;
  text-align: start;
}

.account-card__summary {
  flex-direction: column;
  justify-content: center;
}

.account-card__open {
  align-items: center;
  gap: 0.75rem;
}

.account-card__settings {
  display: grid;
  flex: none;
  place-items: center;
  block-size: 2.75rem;
  inline-size: 2.75rem;
}

.account-card__open:active,
.account-card__settings:active {
  background-image: var(--numen-press-layer);
}

.account-card__open:focus-visible,
.account-card__settings:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
}

.account-card__icon {
  flex: none;
}

.account-card__text {
  min-inline-size: 0;
}

.account-card__title,
.account-card__detail {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.account-card__title {
  font-weight: var(--numen-weight-semibold);
}

.account-card__detail {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.account-card--used-up .account-card__detail {
  color: inherit;
}
</style>
