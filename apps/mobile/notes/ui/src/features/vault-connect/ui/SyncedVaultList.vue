<script setup lang="ts">
/**
 * The synced vaults of the account, each with "Connect" while the vault of the phone is not connected, and the button
 * that makes a new synced vault of the phone. A question that notes differ comes with "Get anyway" and "Cancel"; a
 * list that failed comes with "Try again".
 */
import { IonButton, IonItem, IonLabel, IonList } from '@ionic/vue'
import type { RemoteVault } from '@/entities/synced-vault'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  remote: readonly RemoteVault[]
  question: string
  problem: string
  isBusy: boolean
  canConnect: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ connect: [remoteId: string]; 'connect-new': []; confirm: []; cancel: []; retry: [] }>()
</script>

<template>
  <section class="vault-list">
    <h2 class="vault-list__title">{{ WORDS.cloudVaults }}</h2>
    <IonList v-if="remote.length > 0" inset class="vault-list__rows">
      <IonItem
        v-for="vault in remote"
        :key="vault.remoteId"
        lines="none"
        data-testid="remote-vault"
        :data-vault-name="vault.name"
      >
        <IonLabel class="vault-list__name">{{ vault.name }}</IonLabel>
        <IonButton
          v-if="canConnect"
          slot="end"
          :disabled="isBusy"
          data-testid="connect-vault"
          @click="emit('connect', vault.remoteId)"
        >
          {{ WORDS.connect }}
        </IonButton>
      </IonItem>
    </IonList>
    <p v-else-if="!problem" class="vault-list__empty">{{ WORDS.noCloudVaults }}</p>
    <div v-if="question" class="vault-list__question" role="alertdialog">
      <p>{{ question }}</p>
      <div class="vault-list__answers">
        <IonButton fill="outline" @click="emit('cancel')">{{ WORDS.cancel }}</IonButton>
        <IonButton :disabled="isBusy" data-testid="confirm-connect" @click="emit('confirm')">
          {{ WORDS.getAnyway }}
        </IonButton>
      </div>
    </div>
    <div v-if="problem" class="vault-list__problem" role="alert">
      <p>{{ problem }}</p>
      <IonButton fill="outline" @click="emit('retry')">{{ WORDS.tryAgain }}</IonButton>
    </div>
    <IonButton
      v-if="canConnect"
      expand="block"
      fill="outline"
      :disabled="isBusy"
      data-testid="new-synced-vault"
      @click="emit('connect-new')"
    >
      {{ WORDS.newSyncedVault }}
    </IonButton>
  </section>
</template>

<style scoped>
.vault-list {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.vault-list__title {
  margin: 0;
  font-size: 1.0625rem;
  font-weight: var(--numen-weight-semibold);
}

.vault-list__rows {
  margin: 0;
}

.vault-list__rows ion-item {
  --min-height: 3.5rem;
}

.vault-list__name {
  font-weight: var(--numen-weight-medium);
}

.vault-list__empty {
  margin: 0;
  color: var(--numen-text-2);
}

.vault-list__question,
.vault-list__problem {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  padding: 1rem;
  border-radius: var(--numen-radius);
  background: var(--numen-caution-bg);
  color: var(--numen-caution-fg);
}

.vault-list__problem {
  background: var(--numen-alarm-bg);
  color: var(--numen-alarm);
}

.vault-list__question p,
.vault-list__problem p {
  margin: 0;
  line-height: var(--numen-line-height-relaxed);
}

.vault-list__answers {
  display: flex;
  justify-content: flex-end;
  gap: 0.5rem;
}

.vault-list ion-button {
  min-block-size: 3rem;
}
</style>
