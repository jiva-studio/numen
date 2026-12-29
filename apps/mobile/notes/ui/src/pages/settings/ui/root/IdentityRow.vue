<script setup lang="ts">
/**
 * The identity on the first page of the settings, a card of its own: the offer to create one when the phone has none,
 * else its name over the short form of its fingerprint, which is empty while it is not known.
 */
import { computed } from 'vue'
import { ChevronRight, Fingerprint, UserRound } from '@lucide/vue'
import { SettingsGroup } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ code: string; isMissing: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [] }>()

/* --------------------------------- State ---------------------------------- */
const icon = computed(() => (props.isMissing ? UserRound : Fingerprint))
</script>

<template>
  <SettingsGroup>
    <button
      type="button"
      class="settings-row-numen identity-row"
      data-testid="settings-account"
      @click="emit('open')"
    >
      <span class="identity-row__face">
        <component :is="icon" :size="24" aria-hidden="true" />
      </span>
      <span class="identity-row__text">
        <span class="identity-row__title">
          {{ isMissing ? t('settings.identity.create') : t('settings.identity.title') }}
        </span>
        <span v-if="code" class="identity-row__code">{{ code }}</span>
      </span>
      <ChevronRight class="identity-row__chevron" :size="18" aria-hidden="true" />
    </button>
  </SettingsGroup>
</template>

<style scoped>
.identity-row__face {
  display: grid;
  flex: none;
  place-items: center;
  inline-size: 3rem;
  block-size: 3rem;
  border-radius: var(--numen-radius-pill);
  background: var(--numen-bubble-bg);
  color: var(--numen-accent);
}

.identity-row__text {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 0.125rem;
  min-inline-size: 0;
}

.identity-row__title {
  font-weight: var(--numen-weight-semibold);
}

.identity-row__code {
  color: var(--numen-hushed);
  font-family: var(--numen-font-mono);
  font-size: var(--numen-text-2);
  letter-spacing: var(--numen-tracking-code);
}

.identity-row__chevron {
  flex: none;
  color: var(--numen-hushed);
}
</style>
