<script setup lang="ts">
/**
 * What is wrong with the file of an open tab: the error of its last read or write, and a removed file
 * with the offer to recreate it. The tab supplies the wording.
 */
import { Button } from '@numen/ui'

// --- Props & Emits ---
interface FileStateWords {
  readonly gone: string
  readonly makeAgain: string
}

defineProps<{
  errorMessage: string
  isGone: boolean
  words: FileStateWords
}>()

defineEmits<{
  keep: []
}>()
</script>

<template>
  <p v-if="errorMessage" class="caution" role="alert">{{ errorMessage }}</p>

  <p v-if="isGone" class="caution caution--conflict" role="status">
    {{ words.gone }}
    <Button size="small" @click="$emit('keep')">{{ words.makeAgain }}</Button>
  </p>
</template>
