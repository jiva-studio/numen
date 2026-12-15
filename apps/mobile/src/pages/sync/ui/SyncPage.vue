<script setup lang="ts">
/**
 * The Numen Sync screen of the phone. With no identity it offers "Create identity" and "Restore from words"; with one
 * it shows the identity fingerprint, the recovery words the phone keeps, and the vault of the phone: the synced vaults
 * to connect it to, or its status once it is connected. "Back" emits `close`.
 */
import { computed } from 'vue'
import {
  IonButton,
  IonContent,
  IonHeader,
  IonProgressBar,
  IonTitle,
  IonToolbar,
} from '@ionic/vue'
import type { IdentityApi } from '@/entities/identity'
import type { SyncApi } from '@/entities/synced-vault'
import { IdentityCreate } from '@/features/identity-create'
import { RestoreWords } from '@/features/identity-restore'
import { RecoveryWordsPanel } from '@/features/recovery-words'
import { SyncedVaultList } from '@/features/vault-connect'
import type { RecoveryWordsApi } from '@/shared/api/recoveryWords'
import { useSyncPage } from '../model/useSyncPage'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ identity: IdentityApi; sync: SyncApi; words: RecoveryWordsApi }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: [] }>()

/* --------------------------------- State ---------------------------------- */
const { stage, phoneIdentity, problem, recoveryWords, create, restore, connection, steps } = useSyncPage(props)
const { connect } = connection
const noticeClass = computed(() => (recoveryWords.notice.value.isProblem ? 'sync__problem' : 'sync__note'))
</script>

<template>
  <div class="ion-page" data-testid="sync-screen">
    <IonHeader>
      <IonToolbar>
        <IonButton slot="start" fill="clear" data-testid="close-sync" @click="emit('close')">
          {{ WORDS.back }}
        </IonButton>
        <IonTitle>{{ WORDS.title }}</IonTitle>
      </IonToolbar>
      <IonProgressBar v-if="stage === 'loading'" type="indeterminate" />
    </IonHeader>
    <IonContent class="ion-padding">
      <section v-if="stage === 'noIdentity'" class="sync__block sync__choice">
        <p class="sync__lead">{{ WORDS.noIdentity }}</p>
        <IonButton expand="block" data-testid="create-identity" @click="steps.startCreate">
          {{ WORDS.createIdentity }}
        </IonButton>
        <IonButton expand="block" fill="outline" data-testid="restore-from-words" @click="steps.startRestore">
          {{ WORDS.restoreFromWords }}
        </IonButton>
      </section>
      <IdentityCreate
        v-if="stage === 'create'"
        class="sync__block"
        :words="create.words.value"
        :problem="create.problem.value"
        :is-busy="create.isBusy.value"
        @share="recoveryWords.share(create.words.value)"
        @copy="recoveryWords.copy(create.words.value)"
        @finish="steps.finishCreate"
      />
      <RestoreWords
        v-if="stage === 'restore'"
        v-model:text="restore.text.value"
        class="sync__block"
        :problem="restore.problem.value"
        :is-busy="restore.isBusy.value"
        @restore="steps.finishRestore"
        @cancel="restore.cancel"
      />
      <section v-if="stage === 'identity' && phoneIdentity" class="sync__block sync__card">
        <span class="sync__label">{{ WORDS.identityFingerprint }}</span>
        <span class="sync__fingerprint">{{ phoneIdentity.accountFingerprint }}</span>
      </section>
      <RecoveryWordsPanel
        v-if="stage === 'identity'"
        class="sync__block"
        :state="recoveryWords.state.value"
        :shown="recoveryWords.shown.value"
        @show="recoveryWords.show"
        @share="recoveryWords.share(recoveryWords.shown.value)"
        @copy="recoveryWords.copy(recoveryWords.shown.value)"
        @finish="recoveryWords.finish"
      />
      <section v-if="stage === 'identity' && connection.label.value" class="sync__block sync__card">
        <span class="sync__label">{{ WORDS.phoneVault }}</span>
        <span class="sync__status" data-testid="vault-status">{{ connection.label.value }}</span>
      </section>
      <SyncedVaultList
        v-if="stage === 'identity' && !connection.label.value"
        class="sync__block"
        :remote="connect.remote.value"
        :question="connect.confirmation.question.value"
        :problem="connect.problem.value"
        :is-busy="connect.isBusy.value"
        :can-connect="connection.isConnectable.value"
        @connect="connect.connectExisting"
        @connect-new="connect.connectNew"
        @confirm="connect.confirmation.confirm"
        @cancel="connect.confirmation.cancel"
        @retry="connect.load"
      />
      <p v-if="recoveryWords.notice.value.text" class="sync__block" :class="noticeClass" role="status">
        {{ recoveryWords.notice.value.text }}
      </p>
      <p v-if="problem" class="sync__block sync__problem" role="alert">{{ problem }}</p>
    </IonContent>
  </div>
</template>

<style scoped>
.sync__block {
  max-inline-size: 36rem;
  margin: 0 auto 1.5rem;
}

.sync__choice {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.sync__lead {
  margin: 0 0 0.5rem;
  color: var(--numen-text-2);
  line-height: var(--numen-line-height-relaxed);
}

.sync__choice ion-button {
  margin: 0;
  min-block-size: 3rem;
}

.sync__card {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  padding: 1rem;
  border-radius: var(--numen-radius);
  background: var(--numen-field-bg);
}

.sync__label {
  color: var(--numen-text-3);
  font-size: 0.8125rem;
}

.sync__fingerprint {
  font-family: var(--numen-font-mono);
  font-size: 0.9375rem;
  word-break: break-word;
}

.sync__status {
  font-size: 1.125rem;
  font-weight: var(--numen-weight-semibold);
}

.sync__note,
.sync__problem {
  line-height: var(--numen-line-height-relaxed);
}

.sync__note {
  color: var(--numen-text-2);
}

.sync__problem {
  color: var(--numen-alarm);
}
</style>
