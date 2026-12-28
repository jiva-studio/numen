<script setup lang="ts">
/**
 * The page of identity and licenses. While it reads how the keys are kept it shows that it is loading.
 * On a computer without a system keychain where the way to keep keys is not chosen yet, it shows only
 * the card that asks it; otherwise the account identity of this device, the views plugins registered
 * for this page, then every license declared by the installed plugins with the controls to activate or
 * deactivate this machine.
 */
import { computed, onMounted, ref } from 'vue'
import { BadgeCheck } from '@lucide/vue'
import { EmptyBlock, Spinner, runInBackground } from '@numen/ui'
import { SettingsPage } from '@numen/plugin-manager'
import { KeyFileHost, KeyFileStart } from '@/features/key-file'
import { type InstallationLicenses, LicenseCard } from '@/features/license-settings'
import type { InstallationIdentity, InstallationPlugin } from '../../types'
import { openKeyFile } from '../../model/openKeyFile'
import { useIdentityPage } from '../../model/useIdentityPage'
import { t } from '@/shared/lib/t'
import IdentitySection from './IdentitySection.vue'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{
  identity: InstallationIdentity
  licenses: InstallationLicenses
  plugin: Pick<InstallationPlugin, 'getIdentityViews'>
  markedSetting?: { readonly setting: string } | null
}>()

const emit = defineEmits<{
  (e: 'back'): void
}>()

/* --------------------------------- State ---------------------------------- */
const page = useIdentityPage(
  () => props.licenses,
  () => props.plugin,
)

const isRead = ref(false)
const isChoiceNeeded = computed(() => props.identity.keyFile.state.value?.isChoiceNeeded === true)
/* Where the page reads how the keys are kept, or asks it first, it shows nothing else. */
const isPageShown = computed(() => isRead.value && !isChoiceNeeded.value)
const isLicensesEmpty = computed(
  () => page.licenses.value.length === 0 && page.views.value.length === 0,
)
/* The open passphrase dialog shows the refusal itself. */
const keyFileProblem = computed(() =>
  props.identity.keyFile.request.value === undefined ? props.identity.keyFile.problem.value : '',
)

onMounted(() => {
  runInBackground(
    openKeyFile(props.identity.keyFile).finally(() => {
      isRead.value = true
    }),
    () => undefined,
  )
})

/* -------------------------------- Handlers -------------------------------- */
function onBack(): void {
  emit('back')
}

function onPlaintext(): void {
  runInBackground(props.identity.keyFile.dialog.choose('plaintext', ''), () => undefined)
}
</script>

<template>
  <SettingsPage :path="[t('common.settings'), t('settings.identityAndLicenses')]" @open="onBack">
    <div class="identity-page">
      <p v-if="!isRead" class="identity-page__loading" role="status" aria-busy="true">
        <Spinner />
        {{ t('common.loading') }}
      </p>

      <KeyFileStart
        v-else-if="isChoiceNeeded"
        :problem="keyFileProblem"
        :is-busy="props.identity.keyFile.isBusy.value"
        @plaintext="onPlaintext"
        @passphrase="props.identity.keyFile.dialog.askPassphrase"
      />

      <IdentitySection
        v-else
        :identity="props.identity"
        :backup-request="props.markedSetting ?? null"
      />

      <template v-if="isPageShown">
        <component
          :is="view.component"
          v-for="view in page.views.value"
          :key="view.pluginId + '/' + view.id"
          :plugin-id="view.pluginId"
        />
      </template>

      <div v-if="isPageShown && isLicensesEmpty" class="settings-card">
        <EmptyBlock
          :icon="BadgeCheck"
          :title="t('licenses.empty')"
          :text="t('licenses.emptyDetail')"
        />
      </div>

      <template v-if="isPageShown">
        <LicenseCard
          v-for="license in page.licenses.value"
          :key="license.id"
          :license="license"
          :activate="page.activate"
          :deactivate="page.deactivate"
        />
      </template>
    </div>

    <KeyFileHost :key-file="props.identity.keyFile" />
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

.identity-page__loading {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 0.5rem;
  margin: 0;
  padding-block: 2rem;
  color: var(--numen-hushed);
}
</style>
