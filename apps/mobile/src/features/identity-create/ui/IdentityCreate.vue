<script setup lang="ts">
/** The recovery words of a new identity, the ways to save them, and "Continue", which creates the identity. */
import { RecoveryWordsSheet } from '@/entities/identity'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ words: readonly string[]; problem: string; isBusy: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ share: []; copy: []; finish: [isSaved: boolean] }>()
</script>

<template>
  <section class="identity-create">
    <h2 class="identity-create__title">{{ WORDS.title }}</h2>
    <RecoveryWordsSheet
      :words="words"
      :action="WORDS.continue"
      :is-busy="isBusy"
      @share="emit('share')"
      @copy="emit('copy')"
      @finish="(isSaved: boolean) => emit('finish', isSaved)"
    />
    <p v-if="problem" class="identity-create__problem" role="alert">{{ problem }}</p>
  </section>
</template>

<style scoped>
.identity-create__title {
  margin: 0 0 0.75rem;
  font-size: 1.25rem;
  font-weight: var(--numen-weight-semibold);
}

.identity-create__problem {
  margin: 0.75rem 0 0;
  color: var(--numen-alarm);
}
</style>
