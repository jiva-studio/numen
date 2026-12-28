<script setup lang="ts">
/**
 * What is wrong with the file of an open tab: the error of its last read or write, and a removed file
 * with the offer to recreate it, each with the offer to give up the text that is not saved.
 */
import { Button } from '@numen/ui'
import { t } from '../../lib/t'

// --- Props & Emits ---
defineProps<{
  errorMessage: string
  isGone: boolean
  hasUnsavedText: boolean
}>()

defineEmits<{
  keep: []
  take: []
}>()
</script>

<template>
  <p v-if="errorMessage" class="caution caution--conflict" role="alert">
    {{ errorMessage }}
    <Button v-if="hasUnsavedText && !isGone" size="small" @click="$emit('take')">
      {{ t('file.takeDisk') }}
    </Button>
  </p>

  <p v-if="isGone" class="caution caution--conflict" role="status">
    {{ t('file.gone') }}
    <Button size="small" @click="$emit('keep')">{{ t('file.recreate') }}</Button>
    <Button v-if="hasUnsavedText" size="small" @click="$emit('take')">
      {{ t('file.takeDisk') }}
    </Button>
  </p>
</template>
