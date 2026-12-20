<script setup lang="ts">
/**
 * The identity of this device: its fingerprints, devices and recovery kit when it has one, and
 * otherwise the way to make one (a dialog of two steps: write down twelve words, check three of them)
 * or to restore one in a dialog from its words or from two sheets of a kit. While the backup of an
 * identity is not made, a reminder offers the kit and the check of the words, and a restore or the
 * identity of another device may replace it once the person confirms.
 */
import { computed } from 'vue'
import { KeyRound } from '@lucide/vue'
import { CardActions, EmptyBlock, IslandCard, Toast, runInBackground } from '@numen/ui'
import { formatError } from '@/shared/api/errors'
import type { InstallationIdentity } from '../../types'
import { useIdentityJoin } from '../../model/useIdentityJoin'
import {
  useIdentitySection,
  useRecoveryKit,
  useWordsBackup,
  BackupReminder,
  RestoreSheetsDialog,
  RestoreTypedDialog,
  RestoreWordsDialog,
  IdentitySetup,
  RecoveryKitDialog,
  RecoveryKitRow,
} from '@/features/identity-settings'
import { WORDS as words } from '../../words'
import { JoinDialog } from '@/features/identity-link'
import { AccountNeeded, type AccountNeed } from '@/entities/identity'
import IdentityDetails from './IdentityDetails.vue'
import { deleteBeforeJoin, getNoneActions } from './restoreActions'
import { watchBackupRequest, type BackupRequest } from './backupRequest'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  identity: InstallationIdentity
  backupRequest?: BackupRequest | null
}>()

/* --------------------------------- State ---------------------------------- */
const backup = useWordsBackup(() => props.identity)
const kit = useRecoveryKit(
  () => props.identity,
  () => onCheckWords(),
)
const section = useIdentitySection(() => props.identity, kit.actions.hold)
const { identity: current, step, setup, call, confirmation, restore, deletion, actions } = section
const { words: restoring, typed: typing, scanning } = restore
const { stage, recoveryWords } = setup
const {
  join,
  open: openJoin,
  close: closeJoin,
} = useIdentityJoin({
  getCalls: () => props.identity.devices.link,
  canJoin: () => current.value === undefined && step.value === 'idle',
  onLinked: onLoadLinkedIdentity,
})
const isBusy = computed(
  () => call.isBusy.value || kit.call.isBusy.value || backup.call.isBusy.value,
)
const isReminded = computed(
  () => current.value !== undefined && !current.value.isBackedUp && !current.value.isRevoked,
)
const toast = computed(() => {
  if (backup.isChecked.value) return words.wordsChecked
  return kit.isSaved.value ? words.kitSaved : ''
})

const noneActions = computed(() => getNoneActions(call.isBusy.value))
const accountNeeded = computed<AccountNeed | undefined>(() =>
  props.identity.isRestoreWaiting.value && !props.identity.account.isEnabled.value
    ? { text: words.restoreNeedsAccount, account: props.identity.account }
    : undefined,
)

/* --------------------------------- Hooks ---------------------------------- */
watchBackupRequest(() => props.backupRequest, current, {
  create: () => actions.startSetup(),
  downloadKit: () => kit.actions.download(),
  checkWords: () => backup.actions.open(),
  report: (caught) => (call.problem.value = formatError(caught)),
})

/* -------------------------------- Handlers -------------------------------- */
function onChooseNone(id: string): void {
  if (id === 'restore-words' || id === 'restore-sheets' || id === 'restore-typed')
    actions.startRestore(id)
  else if (id === 'join') openJoin()
  else runInBackground(actions.startSetup(), (caught) => (call.problem.value = formatError(caught)))
}

function onCheckWords(): void {
  runInBackground(backup.actions.open(), (caught) => (call.problem.value = formatError(caught)))
}

function onReplace(id: string): void {
  if (id !== 'join') {
    onChooseNone(id)
    return
  }
  const report = (problem: string): void => {
    call.problem.value = problem
  }
  runInBackground(
    deleteBeforeJoin(() => props.identity.delete(), openJoin, report),
    (caught) => report(formatError(caught)),
  )
}

function onLoadLinkedIdentity(): void {
  runInBackground(props.identity.load(), (caughtError) => {
    call.problem.value = formatError(caughtError)
  })
}
</script>

<template>
  <template v-if="current">
    <IdentityDetails
      :info="current"
      :problem="call.problem.value"
      :is-busy="isBusy"
      :is-asking-delete="deletion.isAskingDelete.value"
      :devices="identity.devices"
      :account="identity.account"
      @ask="deletion.askDelete"
      @replace="onReplace"
      @confirm="deletion.confirmDelete"
      @cancel="deletion.cancelDelete"
    >
      <BackupReminder
        v-if="isReminded"
        :problem="backup.isOpen.value ? '' : backup.call.problem.value"
        :is-busy="isBusy"
        @download="kit.actions.download"
        @check="onCheckWords"
      />
      <RecoveryKitRow
        :problem="kit.isAsking.value ? '' : kit.call.problem.value"
        :is-busy="isBusy"
        @download="kit.actions.download"
      />
    </IdentityDetails>
    <RecoveryKitDialog
      v-if="kit.isAsking.value"
      :text="kit.proof.text.value"
      :reading="kit.proof.reading.value"
      :problem="kit.call.problem.value"
      :is-busy="kit.call.isBusy.value"
      @change="kit.proof.setText"
      @download="kit.actions.submit"
      @cancel="kit.actions.close"
    />
    <IdentitySetup
      v-if="backup.isOpen.value"
      is-backup
      :stage="backup.setup.stage.value"
      :recovery-words="backup.setup.recoveryWords.value"
      :positions="backup.confirmation.positions.value"
      :entered="backup.confirmation.entered.value"
      :wrong="backup.confirmation.wrong.value"
      :is-complete="backup.confirmation.isComplete.value"
      :problem="backup.call.problem.value"
      :is-busy="backup.call.isBusy.value"
      :is-copied="backup.setup.isCopied.value"
      @change="backup.actions.setEntered"
      @copy="backup.setup.copy"
      @check="backup.setup.showCheck"
      @back="backup.setup.showWords"
      @keep="backup.actions.confirm"
      @cancel="backup.actions.close"
    />
    <Toast :text="toast" />
  </template>

  <IslandCard v-else :title="words.identitySection">
    <template #aside>
      <CardActions :items="noneActions" :more-label="words.moreActions" @choose="onChooseNone" />
    </template>
    <EmptyBlock
      :icon="KeyRound"
      :title="words.identityNoneTitle"
      :text="words.identityNoneDetail"
    />

    <AccountNeeded v-if="accountNeeded && step === 'idle'" v-bind="accountNeeded" />

    <p
      v-if="call.problem.value !== '' && step === 'idle'"
      role="alert"
      class="identity-section__problem"
    >
      {{ call.problem.value }}
    </p>

    <IdentitySetup
      v-if="step === 'setup'"
      :stage="stage"
      :recovery-words="recoveryWords"
      :positions="confirmation.positions.value"
      :entered="confirmation.entered.value"
      :wrong="confirmation.wrong.value"
      :is-complete="confirmation.isComplete.value"
      :problem="call.problem.value"
      :is-busy="call.isBusy.value"
      :is-copied="setup.isCopied.value"
      @change="actions.setEntered"
      @copy="setup.copy"
      @check="setup.showCheck"
      @back="setup.showWords"
      @keep="actions.keep"
      @cancel="actions.cancel"
    />
  </IslandCard>

  <JoinDialog
    v-if="join"
    :state="join.state.value"
    :account="identity.account"
    @change="join.setText"
    @scanned="join.scan"
    @extra="join.pressExtra"
    @submit="join.submit"
    @decline="join.decline"
    @close="closeJoin"
  />

  <RestoreWordsDialog
    v-if="step === 'restore-words'"
    :text="restoring.text.value"
    :reading="restoring.reading.value"
    :problem="call.problem.value"
    :is-busy="call.isBusy.value"
    :account-needed="accountNeeded"
    @change="restoring.setText"
    @restore="actions.restore"
    @cancel="actions.cancel"
  />

  <RestoreSheetsDialog
    v-if="step === 'restore-sheets'"
    :slots="scanning.slots.value"
    :note="scanning.note.value"
    :problem="call.problem.value"
    :is-busy="call.isBusy.value"
    :account-needed="accountNeeded"
    @scanned="scanning.scan"
    @cancel="actions.cancel"
  />

  <RestoreTypedDialog
    v-if="step === 'restore-typed'"
    :sheets="typing.sheets.value"
    :reading="typing.reading.value"
    :problem="call.problem.value"
    :is-busy="call.isBusy.value"
    :account-needed="accountNeeded"
    @change="typing.setSheet"
    @restore="actions.restoreTyped"
    @cancel="actions.cancel"
  />
</template>

<style scoped>
.identity-section__problem {
  margin: 0;
  font-size: var(--numen-text-2);
  color: var(--numen-alarm);
  text-align: center;
  padding-block-end: var(--numen-inset-wide);
}
</style>
