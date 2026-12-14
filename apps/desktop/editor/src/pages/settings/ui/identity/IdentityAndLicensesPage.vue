<script setup lang="ts">
/**
 * The page of identity and licenses: on a computer without a system keychain where the way to keep keys
 * is not chosen yet, the card that asks it first; the account identity of this device, the views plugins registered for
 * this page, then every license declared by the installed plugins with the controls to activate or
 * deactivate this machine.
 */
import { computed, onMounted } from 'vue'
import { BadgeCheck } from '@lucide/vue'
import { EmptyBlock, runInBackground } from '@numen/ui'
import { SettingsPage } from '@numen/plugin-manager'
import { KeyFileRow, KeyFileStart } from '@/features/key-file'
import { type InstallationLicenses, LicenseCard } from '@/features/license-settings'
import type { InstallationIdentity, InstallationPlugin } from '../../types'
import { openKeyFile } from '../../model/openKeyFile'
import { useIdentityPage } from '../../model/useIdentityPage'
import { WORDS as words } from '../../words'
import IdentitySection from './IdentitySection.vue'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{
  identity: InstallationIdentity
  licenses: InstallationLicenses
  plugin: Pick<InstallationPlugin, 'getIdentityViews'>
}>()

const emit = defineEmits<{
  (e: 'back'): void
}>()

/* --------------------------------- State ---------------------------------- */
const page = useIdentityPage(
  () => props.licenses,
  () => props.plugin,
)

const keyFileState = computed(() => props.identity.keyFile.state.value)
/* The open key file dialog shows the refusal itself. */
const keyFileProblem = computed(() =>
  props.identity.keyFile.request.value === undefined ? props.identity.keyFile.problem.value : '',
)

onMounted(() => {
  runInBackground(openKeyFile(props.identity.keyFile), () => undefined)
})

/* -------------------------------- Handlers -------------------------------- */
function onBack(): void {
  emit('back')
}
</script>

<template>
  <SettingsPage :path="[words.settings, words.identityAndLicenses]" @open="onBack">
    <div class="identity-page">
      <KeyFileStart
        v-if="keyFileState?.isChoiceNeeded"
        :problem="keyFileProblem"
        :is-busy="props.identity.keyFile.isBusy.value"
        @choose="props.identity.keyFile.dialog.choose"
      />

      <IdentitySection :identity="props.identity" />

      <KeyFileRow
        v-if="keyFileState && keyFileState.isInUse && !keyFileState.isChoiceNeeded"
        :state="keyFileState"
        @change="props.identity.keyFile.dialog.change"
        @unlock="props.identity.keyFile.askWhenNeeded"
      />

      <component
        :is="view.component"
        v-for="view in page.views.value"
        :key="view.pluginId + '/' + view.id"
        :plugin-id="view.pluginId"
      />

      <div
        v-if="page.licenses.value.length === 0 && page.views.value.length === 0"
        class="settings-card"
      >
        <EmptyBlock
          :icon="BadgeCheck"
          :title="words.licensesEmpty"
          :text="words.licensesEmptyDetail"
        />
      </div>

      <LicenseCard
        v-for="license in page.licenses.value"
        :key="license.id"
        :license="license"
        :activate="page.activate"
        :deactivate="page.deactivate"
      />
    </div>
  </SettingsPage>
</template>

<style scoped>
.identity-page {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  inline-size: 100%;
  max-inline-size: var(--settings-measure);
  margin-inline: auto;
}
</style>
