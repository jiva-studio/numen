<script setup lang="ts">
/**
 * The dialog that restores an identity from the 12 recovery words in one field. The restore waits until
 * the 12 words are in.
 */
import { computed } from 'vue'
import { Button } from '@numen/ui'
import type { ProofReading } from '../model/readProof'
import { t } from '@/shared/lib/t'
import IdentityDialog from './IdentityDialog.vue'
import RecoveryProofField from './RecoveryProofField.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  text: string
  reading: ProofReading
  problem: string
  isBusy: boolean
}>()

const emit = defineEmits<{
  (e: 'change', value: string): void
  (e: 'restore'): void
  (e: 'cancel'): void
}>()

/* --------------------------------- State ---------------------------------- */
const isComplete = computed(() => props.reading.proof !== undefined)
</script>

<template>
  <IdentityDialog
    :title="t('identity.recoveryWords')"
    :hint="t('restore.wordsHint')"
    @submit="emit('restore')"
    @cancel="emit('cancel')"
  >
    <RecoveryProofField
      :text="text"
      :reading="reading"
      :problem="problem"
      :is-disabled="isBusy"
      :placeholder="t('proof.wordsPlaceholder')"
      @change="(value) => emit('change', value)"
    />
    <template #actions>
      <Button type="button" variant="ghost" :disabled="isBusy" @click="emit('cancel')">
        {{ t('common.cancel') }}
      </Button>
      <Button type="submit" variant="solid" :disabled="isBusy || !isComplete">
        {{ isBusy ? t('restore.restoring') : t('restore.restore') }}
      </Button>
    </template>
  </IdentityDialog>
</template>
