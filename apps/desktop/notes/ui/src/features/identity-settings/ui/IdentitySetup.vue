<script setup lang="ts">
/**
 * The dialog that sets up a new identity in two steps: the twelve recovery words and
 * the check of three of them. For a new identity nothing is kept unless the check passes; for the backup
 * of the words this device keeps, the passed check makes the backup and the dialog links the manual.
 */
import { computed } from 'vue'
import { ExternalLink } from '@lucide/vue'
import { t } from '@/shared/lib/t'
import { BACKUP_DOCS_URL } from '../lib/backupDocsUrl'
import ConfirmWords from './ConfirmWords.vue'
import IdentityDialog from './IdentityDialog.vue'
import IdentitySetupActions from './IdentitySetupActions.vue'
import type { IdentitySetupProps } from './IdentitySetup.types'
import RecoveryWords from './RecoveryWords.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<IdentitySetupProps>()

const emit = defineEmits<{
  (e: 'change', position: number, value: string): void
  (e: 'check'): void
  (e: 'back'): void
  (e: 'keep'): void
  (e: 'cancel'): void
  (e: 'copy'): void
}>()

/* --------------------------------- State ---------------------------------- */
const isWords = computed(() => props.stage === 'words')
const hint = computed(() => {
  if (isWords.value) return t('setup.writeDown')
  const [first = 0, second = 0, third = 0] = props.positions
  return t('setup.confirmHint', { first, second, third })
})

/* -------------------------------- Handlers -------------------------------- */
function onSubmit(): void {
  if (isWords.value) emit('check')
  else if (props.isComplete) emit('keep')
}
</script>

<template>
  <IdentityDialog
    :title="isWords ? t('identity.recoveryWords') : t('identity.checkWords')"
    :hint="hint"
    :step="stage"
    @submit="onSubmit"
    @cancel="emit('cancel')"
  >
    <template v-if="isWords">
      <RecoveryWords :recovery-words="recoveryWords" />
      <p class="caution caution--card">{{ t('setup.nobodyRecovers') }}</p>
      <a v-if="isBackup" class="identity-setup__about" :href="BACKUP_DOCS_URL">
        {{ t('backup.about') }}
        <ExternalLink :size="12" aria-hidden="true" />
      </a>
    </template>

    <template v-else>
      <div class="identity-setup__check">
        <ConfirmWords
          :positions="positions"
          :entered="entered"
          :wrong="wrong"
          :is-disabled="isBusy"
          @change="(position, value) => emit('change', position, value)"
          @submit="onSubmit"
        />
        <p v-if="problem !== ''" role="alert" class="identity-setup__problem">
          {{ problem }}
        </p>
      </div>
    </template>

    <template #actions>
      <IdentitySetupActions
        :stage="stage"
        :is-busy="isBusy"
        :is-complete="isComplete"
        :is-copied="isCopied"
        @cancel="emit('cancel')"
        @copy="emit('copy')"
        @back="emit('back')"
      />
    </template>
  </IdentityDialog>
</template>

<style scoped>
.identity-setup__check {
  display: flex;
  flex-direction: column;
  gap: var(--numen-inset);
}

.identity-setup__about {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  font-size: var(--numen-text-2);
  color: var(--numen-hushed);
}

.identity-setup__problem {
  margin: 0;
  font-size: var(--numen-text-2);
  color: var(--numen-alarm);
}
</style>
