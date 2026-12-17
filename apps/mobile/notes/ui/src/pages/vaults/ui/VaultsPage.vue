<script setup lang="ts">
/**
 * The vaults of the phone. Tapping one opens it, "New vault" makes an empty one and opens it, and a synced vault that
 * is not on the phone yet is made on the phone, connected and opened. The vault the core opened is emitted as
 * `opened`; "Back" emits `close`. While a vault opens, "Back" is off and `busy` is emitted true, so the screen is not
 * closed before the core answers.
 */
import { watch } from 'vue'
import { IonButton, IonContent, IonHeader, IonProgressBar, IonTitle, IonToolbar } from '@ionic/vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { Vault, VaultApi } from '@/entities/vault'
import { useVaultSwitch, VaultList } from '@/features/vault-switch'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ vaults: VaultApi; openId: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: []; opened: [vault: Vault]; busy: [isBusy: boolean] }>()

/* --------------------------------- State ---------------------------------- */
const { vaults, synced, problem, isBusy, load, open, create, openSynced } = useVaultSwitch(props.vaults, (vault) =>
  emit('opened', vault),
)
runInBackground(load(), reportFailure)
watch(isBusy, (busy) => emit('busy', busy))
</script>

<template>
  <div class="ion-page" data-testid="vaults-screen">
    <IonHeader>
      <IonToolbar>
        <IonButton slot="start" fill="clear" :disabled="isBusy" data-testid="close-vaults" @click="emit('close')">
          {{ WORDS.back }}
        </IonButton>
        <IonTitle>{{ WORDS.title }}</IonTitle>
      </IonToolbar>
      <IonProgressBar v-if="isBusy" type="indeterminate" />
    </IonHeader>
    <IonContent class="ion-padding">
      <VaultList
        :vaults="vaults"
        :synced="synced"
        :open-id="openId"
        :problem="problem"
        :is-busy="isBusy"
        @open="open"
        @create="create"
        @open-synced="openSynced"
      />
    </IonContent>
  </div>
</template>
