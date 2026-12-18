<script setup lang="ts">
import { Button } from '@numen/ui'
import type { IdentityApi } from '@/entities/identity'
import type { SyncApi } from '@/entities/synced-vault'
import { DictationLanguageSetting, type useDictationLanguage } from '@/features/dictation'
import { TabTransitionSetting, type useTabTransition } from '@/features/tab-transition'
import { SyncPage } from '@/pages/sync'
import type { RecoveryWordsApi } from '@/shared/api/recoveryWords'
import { WORDS } from './words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  identity: IdentityApi
  sync: SyncApi
  words: RecoveryWordsApi
  language: ReturnType<typeof useDictationLanguage>
  tabTransition: ReturnType<typeof useTabTransition>
  isDictationOpen: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'open-dictation': [] }>()
</script>

<template>
  <SyncPage v-show="!isDictationOpen" :identity="identity" :sync="sync" :words="words">
    <template #preferences>
      <TabTransitionSetting
        :is-simple="tabTransition.isSimple.value"
        :is-busy="tabTransition.isBusy.value"
        :error="tabTransition.error.value"
        @select="tabTransition.save"
      />
      <Button
        class="app-settings__action"
        variant="outline"
        data-testid="open-dictation-settings"
        @click="emit('open-dictation')"
      >
        {{ WORDS.dictation }}
      </Button>
    </template>
  </SyncPage>
  <section v-if="isDictationOpen" data-testid="dictation-settings">
    <h1 class="app-settings__title">{{ WORDS.dictation }}</h1>
    <DictationLanguageSetting
      :language="language.language.value"
      :is-busy="language.isBusy.value"
      :error="language.error.value"
      @select="language.save"
    />
  </section>
</template>

<style scoped>
.app-settings__action {
  display: flex;
  inline-size: 100%;
  max-inline-size: 36rem;
  min-block-size: 3rem;
  margin: 0 auto 1.5rem;
}

.app-settings__title {
  margin: 0 0.25rem 1.5rem;
  font-size: var(--numen-phone-title);
  font-weight: var(--numen-weight-bold);
  letter-spacing: var(--numen-tracking-tighter);
}
</style>
