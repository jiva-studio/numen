<script setup lang="ts">
/**
 * The vaults of the phone, the one it shows marked, then "New vault", then the synced vaults of the identity that are
 * not on the phone yet. Tapping a vault emits `open`, "New vault" emits `create` and a synced vault `open-synced`.
 */
import { IonItem, IonLabel, IonList, IonListHeader } from '@ionic/vue'
import type { SyncedVault, Vault } from '@/entities/vault'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  vaults: readonly Vault[]
  synced: readonly SyncedVault[]
  openId: string
  problem: string
  isBusy: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [id: string]; create: []; 'open-synced': [vault: SyncedVault] }>()
</script>

<template>
  <section class="vault-switch">
    <IonList inset class="vault-switch__rows">
      <IonItem
        v-for="vault in vaults"
        :key="vault.id"
        button
        lines="none"
        :disabled="isBusy"
        :class="{ 'vault-switch__open': vault.id === openId }"
        :aria-current="vault.id === openId ? 'true' : undefined"
        data-testid="phone-vault"
        :data-vault-name="vault.name"
        @click="emit('open', vault.id)"
      >
        <IonLabel>{{ vault.name }}</IonLabel>
      </IonItem>
      <IonItem button lines="none" :disabled="isBusy" data-testid="new-vault" @click="emit('create')">
        <IonLabel class="vault-switch__new">{{ WORDS.newVault }}</IonLabel>
      </IonItem>
    </IonList>
    <IonList v-if="synced.length > 0" inset class="vault-switch__rows">
      <IonListHeader>{{ WORDS.syncedVaults }}</IonListHeader>
      <IonItem
        v-for="vault in synced"
        :key="vault.remoteId"
        button
        lines="none"
        :disabled="isBusy"
        data-testid="synced-vault"
        :data-vault-name="vault.name"
        @click="emit('open-synced', vault)"
      >
        <IonLabel>{{ vault.name }}</IonLabel>
      </IonItem>
    </IonList>
    <p v-if="problem" class="vault-switch__problem" role="alert">{{ problem }}</p>
  </section>
</template>

<style scoped>
.vault-switch {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.vault-switch__rows {
  margin: 0;
}

.vault-switch__rows ion-item {
  --min-height: 3.5rem;
}

.vault-switch__open {
  --background: var(--numen-bubble-bg);
  font-weight: var(--numen-weight-semibold);
}

.vault-switch__new {
  color: var(--numen-accent);
}

.vault-switch__problem {
  margin: 0;
  padding: 1rem;
  border-radius: var(--numen-radius);
  background: var(--numen-alarm-bg);
  color: var(--numen-alarm);
  line-height: var(--numen-line-height-relaxed);
}
</style>
