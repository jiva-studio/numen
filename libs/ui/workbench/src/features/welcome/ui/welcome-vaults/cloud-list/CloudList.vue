<script setup lang="ts">
import { computed } from 'vue'
/** Cloud vaults not on this device; their letters start at `start`. */
import { Cloud } from '@lucide/vue'
import { splitLeadingEmoji, type Keystroke } from '@numen/ui'
import { getVaultLetter } from '../../../lib/letters'
import { WelcomeRow } from '../../welcome-row'
import type { CloudVaultRow } from '../../../model/welcome'

const props = defineProps<{
  vaults: readonly CloudVaultRow[]
  start: number
}>()

defineEmits<{
  /** A vault of the cloud chosen. */
  (event: 'open', id: string): void
}>()

const names = computed(() => props.vaults.map((one) => splitLeadingEmoji(one.name)))

const getKeys = (at: number): Keystroke | undefined => {
  const letter = getVaultLetter(props.start + at)
  return letter ? { icons: [], letter } : undefined
}
</script>

<template>
  <ul class="welcome-page__list">
    <li v-for="(one, at) in vaults" :key="one.id">
      <WelcomeRow
        class="welcome-page__row--cloud"
        :icon="Cloud"
        :emoji="names[at]?.emoji"
        :text="names[at]?.label ?? one.name"
        :keys="getKeys(at)"
        @click="$emit('open', one.id)"
      >
        <span class="welcome-page__size">{{ one.detail }}</span>
      </WelcomeRow>
    </li>
  </ul>
</template>

<style scoped>
.welcome-page__list {
  --gap: 0.1rem;

  display: flex;
  flex-direction: column;
  gap: var(--gap);
  margin: 0;
  padding: 0;
  list-style: none;
}

/* The size of the vault, at the far end of its row. */
.welcome-page__size {
  flex: none;
  color: var(--numen-edge-label);
  font-size: var(--numen-text-1);
}
</style>
