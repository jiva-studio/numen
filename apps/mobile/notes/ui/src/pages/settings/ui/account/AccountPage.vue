<script setup lang="ts">
/**
 * The page of the identity. With none: what Numen Sync needs, and the three ways to get one, each a page (create it,
 * restore it from the 12 words, or use the identity of another device by its QR code). With one: its fingerprint,
 * that the recovery words were checked once the backup is done (until then it is a problem of the screen, which opens
 * the words, and the identity may be replaced by a restore from the 12 words, once a sheet asked), and the link of a new
 * device by the QR code of this phone, then the deletion of the identity from this phone, which asks first and is not
 * connected yet.
 */
import { ref } from 'vue'
import { Fingerprint } from '@lucide/vue'
import { ActionSheet, CodeHeading, PageNote, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import type { PhoneIdentity } from '@/entities/identity'
import { DEVICE_LINK_WORDS } from '@/features/device-link'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ identity: PhoneIdentity | undefined; isReplaceAsked: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ create: []; restore: []; scan: []; link: []; replace: []; keep: [] }>()

/* --------------------------------- State ---------------------------------- */
const isDeleting = ref(false)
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
    <SettingsGroup v-else>
      <ValueRow
        :title="WORDS.restoreFromWords"
        :detail="WORDS.restoreFromWordsDetail"
        is-page
        data-testid="restore-from-words"
        @open="emit('restore')"
      />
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
    <SettingsGroup>
      <ValueRow :title="WORDS.deleteIdentity" :detail="WORDS.deleteIdentityTitle" @open="isDeleting = true" />
    </SettingsGroup>
    <ActionSheet
      v-model:open="isDeleting"
      :title="WORDS.deleteIdentityTitle"
      :detail="WORDS.deleteIdentityWarning"
      :items="[]"
      :cancel-label="WORDS.cancel"
      :done-label="WORDS.delete"
      done-tone="alarm"
    />
    <ActionSheet
      :open="isReplaceAsked"
      :title="WORDS.replaceTitle"
      :detail="WORDS.replaceText"
      :items="[]"
      :cancel-label="WORDS.cancel"
      :done-label="WORDS.replace"
      done-tone="alarm"
      @done="emit('replace')"
      @cancel="emit('keep')"
    />
  </template>
</template>
