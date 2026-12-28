<script setup lang="ts">
/**
 * What is wrong with the file of an open tab: the error of its last read or write, and a removed file
 * with the offer to recreate it, each with the offer to give up the text that is not saved. The tab
 * supplies the wording.
 */
import { Button } from '@numen/ui'

// --- Props & Emits ---
interface FileStateWords {
  readonly gone: string
  readonly makeAgain: string
  readonly take: string
}

defineProps<{
  errorMessage: string
  isGone: boolean
  hasUnsavedText: boolean
  words: FileStateWords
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
      {{ words.take }}
    </Button>
  </p>

  <p v-if="isGone" class="caution caution--conflict" role="status">
    {{ words.gone }}
    <Button size="small" @click="$emit('keep')">{{ words.makeAgain }}</Button>
    <Button v-if="hasUnsavedText" size="small" @click="$emit('take')">{{ words.take }}</Button>
  </p>
</template>
