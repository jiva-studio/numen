<script setup lang="ts">
/** The card over the field that asks for the name of a vault: the button that makes or renames it, emitted as `apply`. */
import { Pencil, Plus } from '@lucide/vue'
import type { NamingButton, VaultNaming } from '../lib/vaultNaming'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ kind: VaultNaming['kind']; button: NamingButton }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ apply: [] }>()
</script>

<template>
  <div class="vault-name-card card-numen">
    <button
      type="button"
      class="vault-name-card__button sheet-button-numen"
      data-testid="apply-vault-name"
      :disabled="!button.canApply"
      @click="emit('apply')"
    >
      <component
        :is="kind === 'new' ? Plus : Pencil"
        class="vault-name-card__icon"
        :size="18"
        aria-hidden="true"
      />
      <span class="vault-name-card__text">{{ button.text }}</span>
    </button>
  </div>
</template>

<style scoped>
.vault-name-card {
  flex: none;
  padding: var(--numen-sheet-inset);
}

.vault-name-card__button {
  inline-size: 100%;
}

.vault-name-card__button:disabled {
  opacity: 0.5;
  cursor: default;
}

.vault-name-card__icon {
  flex: none;
}

.vault-name-card__text {
  min-inline-size: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
