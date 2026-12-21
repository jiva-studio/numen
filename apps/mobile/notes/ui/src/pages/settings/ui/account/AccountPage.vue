<script setup lang="ts">
/**
 * The page of the identity. With none: what Numen Sync needs, and the two ways to get one, each a page (create it, or
 * restore it from the 12 words). With one: its fingerprint, and that the recovery words were checked once the backup
 * is done (until then it is a problem of the screen, which opens the words).
 */
import { Fingerprint } from '@lucide/vue'
import { CodeHeading, PageNote, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import type { PhoneIdentity } from '@/entities/identity'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ identity: PhoneIdentity | undefined }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ create: []; restore: [] }>()
</script>

<template>
  <template v-if="identity === undefined">
    <PageNote>{{ WORDS.noIdentity }}</PageNote>
    <SettingsGroup>
      <ValueRow
        :title="WORDS.createIdentity"
        :detail="WORDS.createIdentityDetail"
        is-page
        data-testid="create-identity"
        @open="emit('create')"
      />
      <ValueRow
        :title="WORDS.restoreFromWords"
        :detail="WORDS.restoreFromWordsDetail"
        is-page
        data-testid="restore-from-words"
        @open="emit('restore')"
      />
    </SettingsGroup>
  </template>

  <template v-else>
    <CodeHeading :icon="Fingerprint" :title="WORDS.identity" :code="identity.accountFingerprint" />
    <SettingsGroup v-if="identity.isBackedUp" :title="WORDS.recoveryWords">
      <ValueRow :title="WORDS.wordsChecked" :detail="WORDS.noKeptWords" is-static />
    </SettingsGroup>
  </template>
</template>
