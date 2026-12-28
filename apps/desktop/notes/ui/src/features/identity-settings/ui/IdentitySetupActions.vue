<script setup lang="ts">
/**
 * The buttons at the foot of the identity setup dialog: cancel, copy of the words and the confirmation that
 * the words are written down in the first step, back and continue in the check. The last button submits the
 * form the buttons are in.
 */
import { Button } from '@numen/ui'
import { t } from '@/shared/lib/t'

/* ----------------------------- Props & Emits ------------------------------ */
defineProps<{
  stage: 'words' | 'check'
  isBusy: boolean
  isComplete: boolean
  isCopied: boolean
}>()

const emit = defineEmits<{
  (e: 'cancel'): void
  (e: 'back'): void
  (e: 'copy'): void
}>()
</script>

<template>
  <template v-if="stage === 'words'">
    <Button type="button" variant="ghost" @click="emit('cancel')">
      {{ t('common.cancel') }}
    </Button>
    <Button type="button" variant="ghost" @click="emit('copy')">
      {{ isCopied ? t('common.copied') : t('setup.copy') }}
    </Button>
    <Button type="submit" variant="solid">{{ t('setup.written') }}</Button>
  </template>
  <template v-else>
    <Button type="button" variant="ghost" :disabled="isBusy" @click="emit('back')">
      {{ t('setup.back') }}
    </Button>
    <Button type="submit" variant="solid" :disabled="isBusy || !isComplete">
      {{ isBusy ? t('setup.keeping') : t('common.continue') }}
    </Button>
  </template>
</template>
