<script setup lang="ts">
/**
 * The page of the identity. With none: what Numen Sync needs, and the three ways to get one, each a page (create it,
 * restore it from the 12 words, or use the identity of another device by its QR code). With one: its fingerprint,
 * that the recovery words were checked once the backup is done (until then it is a problem of the screen, which opens
 * the words), and the link of a new device by the QR code of this phone.
 */
import { Fingerprint } from '@lucide/vue'
import { CodeHeading, PageNote, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import type { PhoneIdentity } from '@/entities/identity'
import { DEVICE_LINK_WORDS } from '@/features/device-link'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ identity: PhoneIdentity | undefined }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ create: []; restore: []; scan: []; link: [] }>()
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
      <ValueRow
        :title="DEVICE_LINK_WORDS.useExisting"
        :detail="DEVICE_LINK_WORDS.joinHint"
        is-page
        data-testid="use-existing"
        @open="emit('scan')"
      />
    </SettingsGroup>
  </template>

  <template v-else>
    <CodeHeading :icon="Fingerprint" :title="WORDS.identity" :code="identity.accountFingerprint" />
    <SettingsGroup v-if="identity.isBackedUp" :title="WORDS.recoveryWords">
      <ValueRow :title="WORDS.wordsChecked" :detail="WORDS.noKeptWords" is-static />
    </SettingsGroup>
    <SettingsGroup :title="WORDS.devices">
      <ValueRow
        :title="DEVICE_LINK_WORDS.linkNewDevice"
        :detail="DEVICE_LINK_WORDS.hostStep"
        is-page
        data-testid="link-device"
        @open="emit('link')"
      />
    </SettingsGroup>
  </template>
</template>
