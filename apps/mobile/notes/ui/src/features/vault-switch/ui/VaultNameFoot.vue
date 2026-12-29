<script setup lang="ts">
/**
 * The foot of a page while it asks for the name of a vault, in place of the buttons of the page: the field, open from
 * the start, and over it the card with its button. Back closes it with no name given.
 */
import { computed, onMounted, ref } from 'vue'
import { BarInput, RiseTransition, browserKeyboard, useKeyboardInset } from '@numen/mobile-ui'
import { getNamingWords, type VaultNaming } from '../lib/vaultNaming'
import { useVaultNaming } from '../model/useVaultNaming'
import VaultNameCard from './VaultNameCard.vue'

/* --------------------------------- Props ---------------------------------- */
const naming = defineModel<VaultNaming | null>('naming', { default: null })

/* --------------------------------- State ---------------------------------- */
const { name, button, apply } = useVaultNaming(naming)
const words = computed(getNamingWords)
const inset = useKeyboardInset(browserKeyboard)
const isOpen = ref(false)
const isFieldOpen = computed({
  get: () => isOpen.value,
  set: (open) => {
    isOpen.value = open
    if (!open) naming.value = null
  },
})

/* --------------------------------- Hooks ---------------------------------- */
onMounted(() => {
  isOpen.value = true
})
</script>

<template>
  <div class="vault-name-foot" :style="{ '--keyboard': `${inset}px` }">
    <RiseTransition>
      <VaultNameCard v-if="naming && button" :kind="naming.kind" :button="button" @apply="apply" />
    </RiseTransition>
    <BarInput
      v-model="name"
      v-model:open="isFieldOpen"
      class="vault-name-foot__field"
      rest-inset="calc(var(--numen-float-size) + 0.75rem)"
      :label="words.search"
      :close-label="words.closeSearch"
      :placeholder="words.searchPlaceholder"
      enter-key="done"
      @enter="apply"
    />
  </div>
</template>

<style scoped>
.vault-name-foot {
  position: absolute;
  z-index: 2;
  inset-inline: 0;
  inset-block-end: 0;
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  padding: var(--numen-float-fade) 0.75rem calc(var(--numen-float-bottom) + var(--keyboard));
  background: linear-gradient(transparent, var(--numen-surface) 60%);
  transition: padding-block-end var(--numen-motion) var(--numen-easing);
  pointer-events: none;
}

.vault-name-foot > * {
  pointer-events: auto;
}

.vault-name-foot__field {
  flex: none;
}

@media (prefers-reduced-motion: reduce) {
  .vault-name-foot {
    transition: none;
  }
}
</style>
