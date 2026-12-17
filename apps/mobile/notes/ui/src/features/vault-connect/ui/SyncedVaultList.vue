<script setup lang="ts">
/**
 * The synced vaults of the account, each with "Connect" while the vault of the phone is not connected, and the button
 * that makes a new synced vault of the phone. A question that notes differ comes with "Get anyway" and "Cancel"; a
 * list that failed comes with "Try again".
 */
import { Button } from '@numen/ui'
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
const emit = defineEmits<{
  connect: [remoteId: string]
  'connect-new': []
  confirm: []
  cancel: []
  retry: []
}>()
</script>

<template>
  <section class="vault-list">
    <h2 class="vault-list__title">{{ WORDS.cloudVaults }}</h2>
    <ul v-if="remote.length > 0" class="vault-list__rows">
      <li
        v-for="vault in remote"
        :key="vault.remoteId"
        class="vault-list__row"
        data-testid="remote-vault"
        :data-vault-name="vault.name"
      >
        <span class="vault-list__name">{{ vault.name }}</span>
        <Button
          v-if="canConnect"
          class="vault-list__button"
          :disabled="isBusy"
          data-testid="connect-vault"
          @click="emit('connect', vault.remoteId)"
        >
          {{ WORDS.connect }}
        </Button>
      </li>
    </ul>
    <p v-else-if="!problem" class="vault-list__empty">{{ WORDS.noCloudVaults }}</p>
    <div v-if="question" class="vault-list__question" role="alertdialog">
      <p>{{ question }}</p>
      <div class="vault-list__answers">
        <Button class="vault-list__button" variant="outline" @click="emit('cancel')">
          {{ WORDS.cancel }}
        </Button>
        <Button
          class="vault-list__button"
          :disabled="isBusy"
          data-testid="confirm-connect"
          @click="emit('confirm')"
        >
          {{ WORDS.getAnyway }}
        </Button>
      </div>
    </div>
    <div v-if="problem" class="vault-list__problem" role="alert">
      <p>{{ problem }}</p>
      <Button class="vault-list__button" variant="outline" @click="emit('retry')">
        {{ WORDS.tryAgain }}
      </Button>
    </div>
    <Button
      v-if="canConnect"
      class="vault-list__button vault-list__new"
      variant="outline"
      :disabled="isBusy"
      data-testid="new-synced-vault"
      @click="emit('connect-new')"
    >
      {{ WORDS.newSyncedVault }}
    </Button>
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
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  margin: 0;
  padding: 0;
  list-style: none;
}

.vault-list__row {
  display: flex;
  gap: 0.75rem;
  align-items: center;
  justify-content: space-between;
  min-block-size: 3.5rem;
  padding: 0.25rem 0.5rem 0.25rem 1rem;
  border-radius: var(--numen-radius);
  background: var(--numen-field-bg);
}

.vault-list__name {
  font-weight: var(--numen-weight-medium);
}

.vault-list__empty {
  margin: 0;
  color: var(--numen-hushed);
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

.vault-list__button {
  min-block-size: 3rem;
}

.vault-list__new {
  inline-size: 100%;
}
</style>
