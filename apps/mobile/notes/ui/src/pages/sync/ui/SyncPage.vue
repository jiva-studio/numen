<script setup lang="ts">
/**
 * The Numen Sync screen of the phone. With no identity it offers "Create identity" and "Restore from words"; with one
 * it shows the identity fingerprint, the backup of the identity while it is not made, and the vault of the phone: the
 * synced vaults to connect it to, or its status once it is connected. An identity without backup also offers "Restore
 * from words", which asks first whether to replace it. With no identity "Use existing" reads the QR code of another
 * device with the camera; with one "Link a new device" shows the QR code of the phone.
 */
import { computed } from 'vue'
import { Button, Spinner, type ScannerCamera } from '@numen/ui'
import type { IdentityApi } from '@/entities/identity'
import type { SyncApi } from '@/entities/synced-vault'
import { DEVICE_LINK_WORDS } from '@/features/device-link'
import { IdentityCreate } from '@/features/identity-create'
import { RestoreWords } from '@/features/identity-restore'
import { RecoveryWordsPanel } from '@/features/recovery-words'
import { SyncedVaultList } from '@/features/vault-connect'
import type { RecoveryWordsApi } from '@/shared/api/recoveryWords'
import { useSyncPage } from '../model/useSyncPage'
import { useSyncLink } from '../model/useSyncLink'
import SyncLink from './SyncLink.vue'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  identity: IdentityApi
  sync: SyncApi
  words: RecoveryWordsApi
  camera?: ScannerCamera
}>()

/* --------------------------------- State ---------------------------------- */
const { stage, phoneIdentity, problem, recoveryWords, create, restore, connection, steps } =
  useSyncPage(props)
const { connect } = connection
const link = useSyncLink(props.identity.link, steps.reload)
const { mode: linkMode, device } = link
const noticeClass = computed(() =>
  recoveryWords.notice.value.isProblem ? 'sync__problem' : 'sync__note',
)
</script>

<template>
  <div class="sync" data-testid="sync-screen">
    <h1 v-if="$slots.preferences" class="sync__title">{{ WORDS.settings }}</h1>
    <slot name="preferences" />
    <component :is="$slots.preferences ? 'h2' : 'h1'" class="sync__title">
      {{ WORDS.title }}
    </component>
    <Spinner v-if="stage === 'loading'" class="sync__block" />
    <SyncLink
      v-if="linkMode !== 'none'"
      class="sync__block"
      :mode="linkMode"
      :link="device.link.value"
      :problem="device.problem.value"
      :is-busy="device.isBusy.value"
      :attempt="link.attempt.value"
      v-bind="camera === undefined ? {} : { camera }"
      @scanned="device.readCode"
      @answer="device.answer"
      @retry="link.scan"
      @close="link.close"
    />
    <template v-else>
    <section v-if="stage === 'noIdentity'" class="sync__block sync__choice">
      <p class="sync__lead">{{ WORDS.noIdentity }}</p>
      <Button class="sync__action" data-testid="create-identity" @click="steps.startCreate">
        {{ WORDS.createIdentity }}
      </Button>
      <Button
        class="sync__action"
        variant="outline"
        data-testid="restore-from-words"
        @click="steps.startRestore"
      >
        {{ WORDS.restoreFromWords }}
      </Button>
      <Button
        class="sync__action"
        variant="outline"
        data-testid="use-existing"
        @click="link.scan"
      >
        {{ DEVICE_LINK_WORDS.useExisting }}
      </Button>
    </section>
    <IdentityCreate
      v-if="stage === 'create'"
      class="sync__block"
      :words="create.words.value"
      :problem="create.problem.value"
      :is-busy="create.isBusy.value"
      @share="recoveryWords.handOff.share(create.words.value)"
      @copy="recoveryWords.handOff.copy(create.words.value)"
      @finish="steps.finishCreate"
    />
    <section v-if="stage === 'replace'" class="sync__block sync__choice">
      <h2 class="sync__question">{{ WORDS.replaceTitle }}</h2>
      <p class="sync__lead">{{ WORDS.replaceText }}</p>
      <Button class="sync__action" data-testid="replace-identity" @click="steps.confirmReplace">
        {{ WORDS.replace }}
      </Button>
      <Button
        class="sync__action"
        variant="outline"
        data-testid="keep-identity"
        @click="steps.cancelRestore"
      >
        {{ WORDS.cancel }}
      </Button>
    </section>
    <RestoreWords
      v-if="stage === 'restore'"
      v-model:text="restore.text.value"
      class="sync__block"
      :problem="restore.problem.value"
      :is-busy="restore.isBusy.value"
      @restore="steps.finishRestore"
      @cancel="steps.cancelRestore"
    />
    <section v-if="stage === 'identity' && phoneIdentity" class="sync__block sync__card">
      <span class="sync__label">{{ WORDS.identityFingerprint }}</span>
      <span class="sync__fingerprint">{{ phoneIdentity.accountFingerprint }}</span>
    </section>
    <Button
      v-if="stage === 'identity' && phoneIdentity"
      class="sync__block sync__restore"
      variant="outline"
      data-testid="link-device"
      @click="link.showCode"
    >
      {{ DEVICE_LINK_WORDS.linkNewDevice }}
    </Button>
    <RecoveryWordsPanel
      v-if="stage === 'identity' && phoneIdentity"
      class="sync__block"
      :is-backed-up="phoneIdentity.isBackedUp"
      :step="recoveryWords.step.value"
      :purpose="recoveryWords.purpose.value"
      :shown="recoveryWords.shown.value"
      :positions="recoveryWords.check.positions.value"
      :entered="recoveryWords.check.entered.value"
      :wrong="recoveryWords.check.wrong.value"
      :is-busy="recoveryWords.isBusy.value"
      @check="recoveryWords.actions.open('check')"
      @show="recoveryWords.actions.open('show')"
      @share="recoveryWords.handOff.share(recoveryWords.shown.value)"
      @copy="recoveryWords.handOff.copy(recoveryWords.shown.value)"
      @finish="recoveryWords.actions.finish"
      @back="recoveryWords.actions.back"
      @confirm="steps.confirmWords"
      @set-entered="recoveryWords.check.setEntered"
    />
    <Button
      v-if="stage === 'identity' && phoneIdentity && !phoneIdentity.isBackedUp"
      class="sync__block sync__restore"
      variant="outline"
      data-testid="restore-from-words"
      @click="steps.startRestore"
    >
      {{ WORDS.restoreFromWords }}
    </Button>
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
    <p
      v-if="recoveryWords.notice.value.text"
      class="sync__block"
      :class="noticeClass"
      role="status"
    >
      {{ recoveryWords.notice.value.text }}
    </p>
    <p v-if="problem" class="sync__block sync__problem" role="alert">{{ problem }}</p>
    </template>
  </div>
</template>

<style scoped>
.sync__title {
  margin: 0 0.25rem 1.5rem;
  font-size: var(--numen-phone-title);
  font-weight: var(--numen-weight-bold);
  letter-spacing: var(--numen-tracking-tighter);
}

.sync__block {
  max-inline-size: 36rem;
  margin: 0 auto 1.5rem;
}

.sync__choice {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.sync__question {
  margin: 0;
  font-size: 1.0625rem;
  font-weight: var(--numen-weight-semibold);
}

.sync__lead {
  margin: 0 0 0.5rem;
  color: var(--numen-hushed);
  line-height: var(--numen-line-height-relaxed);
}

.sync__action {
  inline-size: 100%;
  min-block-size: 3rem;
}

.sync__restore {
  display: flex;
  inline-size: 100%;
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
  color: var(--numen-hushed);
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
  color: var(--numen-hushed);
}

.sync__problem {
  color: var(--numen-alarm);
}
</style>
