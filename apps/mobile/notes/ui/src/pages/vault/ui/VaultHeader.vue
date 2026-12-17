<script setup lang="ts">
/**
 * The top of the Notes tab: the name of the vault the phone shows, which emits `open-vaults`, and the action
 * "Numen Sync", which emits `open-sync`.
 */
import { IonButton, IonHeader, IonToolbar } from '@ionic/vue'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ vaultName: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'open-sync': []; 'open-vaults': [] }>()
</script>

<template>
  <IonHeader>
    <IonToolbar>
      <IonButton slot="start" fill="clear" class="vault-header__name" data-testid="open-vaults" @click="emit('open-vaults')">
        {{ vaultName }}
      </IonButton>
      <IonButton slot="end" fill="clear" data-testid="open-sync" @click="emit('open-sync')">
        {{ WORDS.openSync }}
      </IonButton>
    </IonToolbar>
  </IonHeader>
</template>

<style scoped>
.vault-header__name {
  font-weight: var(--numen-weight-semibold);
  text-transform: none;
}
</style>
