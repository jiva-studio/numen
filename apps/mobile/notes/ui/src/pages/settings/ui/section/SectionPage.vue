<script setup lang="ts">
/**
 * The page of one section: what does not work in it, its own blocks, then the settings `sections.json` lists for it,
 * each drawn from the declaration in its plugin's manifest, and the saved chats under the settings of Chats.
 */
import { computed, ref } from 'vue'
import {
  ActionSheet,
  PageNote,
  SearchableChoices,
  SettingsGroup,
  StatusCard,
  ValueRow,
} from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { SettingValue } from '@/entities/plugin-settings'
import { DICTATION_LANGUAGES } from '@/features/dictation'
import { SearchSettings } from '@/features/search-settings'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import type { SettingsApis } from '../../model/settingsApis'
import type { SettingsScreenState } from '../../model/useSettingsScreen'
import { getSettingRows } from '../../lib/settingRows'
import type { Section } from '../../lib/settings'
import AccountPage from '../account/AccountPage.vue'
import ThemeBlock from '../appearance/ThemeBlock.vue'
import SubscriptionPage from '../subscription/SubscriptionPage.vue'
import ChatHistoryBlock from './ChatHistoryBlock.vue'
import SettingGroups from './SettingGroups.vue'
import SyncBlock from './SyncBlock.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  section: Section
  screen: SettingsScreenState
  apis: SettingsApis
  themeName: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: [page: string]
  create: []
  restore: []
  scan: []
  link: []
  replace: []
  keep: []
  words: []
  'open-problem': [id: string]
  failure: [failure: ActionFailure]
}>()

/* --------------------------------- State ---------------------------------- */
const APP_LANGUAGE = 'app/appearance.language'
const { settings, sync, subscription, problems } = props.screen
const { writes } = settings
const { tabTransition, language, appLanguage } = props.apis
const isTransitionOpen = ref(false)
const isAppLanguageOpen = ref(false)
const shownProblems = computed(() =>
  problems.shown.value.filter((one) => one.section === props.section.id),
)
const hasNoIdentity = computed(() => props.apis.state.identity.current.value === null)
const languages = computed(() => [
  { id: 'auto', text: t('settings.automatic') },
  ...DICTATION_LANGUAGES.map((id) => ({ id, text: t(`dictation.languages.${id}`) })),
])
const appLanguages = computed(() =>
  getSettingRows([{ setting: APP_LANGUAGE }], settings.plugins.value).flatMap((row) => row.options),
)
const transitions = computed(() => [
  { id: 'standard', text: t('settings.appearance.standard') },
  { id: 'simple', text: t('settings.appearance.simple') },
])

/* -------------------------------- Handlers -------------------------------- */
function onLeaveAccount(): void {
  runInBackground(props.screen.account.devices.markSeen(), reportFailure)
}

function onChooseLanguage(id: string): void {
  runInBackground(writes.writeLanguage(id), reportFailure)
}

function onChooseTransition(id: string): void {
  runInBackground(writes.writeTransition(id), reportFailure)
}

function onChooseAppLanguage(id: string): void {
  runInBackground(writes.writeAppLanguage(id), reportFailure)
}

function onWrite(name: string, value: SettingValue): void {
  runInBackground(writes.writeSetting(name, value), reportFailure)
}
</script>

<template>
  <StatusCard
    v-for="problem in shownProblems"
    :key="problem.id"
    class="section-page__problem"
    :item="problem"
    :detail="problem.detail"
    :close-label="t('settings.dismiss')"
    :is-static="!problem.page"
    @open="emit('open-problem', problem.id)"
    @dismiss="problems.dismiss(problem.id)"
  />

  <template v-for="block in section.blocks ?? []" :key="block">
    <AccountPage
      v-if="block === 'account'"
      :identity="sync.phoneIdentity.value"
      :has-no-identity="hasNoIdentity"
      :is-backup-asked="problems.isBackupAsked.value"
      :is-replace-asked="sync.stage.value === 'replace'"
      :devices="screen.account.devices"
      :cloud-data="screen.account.cloudData"
      @create="emit('create')"
      @restore="emit('restore')"
      @scan="emit('scan')"
      @link="emit('link')"
      @replace="emit('replace')"
      @keep="emit('keep')"
      @words="emit('words')"
      @leave="onLeaveAccount"
    />
    <SubscriptionPage
      v-else-if="block === 'subscription'"
      :sub="subscription"
      :legal="apis.legal"
      :subscriptions-url="apis.subscriptionsUrl"
      :usage="apis.usage"
      @open="emit('open', $event)"
      @open-link="apis.openLink"
    />
    <ThemeBlock
      v-else-if="block === 'theme'"
      :theme-name="themeName"
      :mode="apis.themes?.mode.value ?? 'system'"
      :is-disabled="!apis.themes"
      @open="emit('open', 'theme')"
      @choose="apis.themes?.chooseMode"
    />
    <template v-else-if="block === 'language'">
      <SettingsGroup>
        <ValueRow
          :title="t('settings.appearance.language')"
          :value="appLanguages.find((one) => one.id === appLanguage.choice.value)?.text ?? ''"
          data-testid="app-language"
          @open="isAppLanguageOpen = true"
        />
      </SettingsGroup>
      <PageNote v-if="appLanguage.error.value" tone="alarm" role="alert">
        {{ appLanguage.error.value }}
      </PageNote>
    </template>
    <template v-else-if="block === 'tabTransition'">
      <SettingsGroup>
        <ValueRow
          :title="t('settings.appearance.tabTransition')"
          :detail="t('settings.appearance.tabTransitionDetail')"
          :value="tabTransition.isSimple.value ? t('settings.appearance.simple') : t('settings.appearance.standard')"
          data-testid="tab-transition"
          @open="isTransitionOpen = true"
        />
      </SettingsGroup>
      <PageNote v-if="tabTransition.error.value" tone="alarm" role="alert">
        {{ tabTransition.error.value }}
      </PageNote>
    </template>
    <SyncBlock
      v-else-if="block === 'sync'"
      :sync="sync"
      :vaults="screen.phoneVaults"
      :has-no-identity="hasNoIdentity"
    />
    <SearchSettings
      v-else-if="block === 'search'"
      :api="apis.search"
      :timer="apis.timer"
      :state="apis.state.search"
      @failure="emit('failure', $event)"
    />
    <template v-else-if="block === 'dictationLanguage'">
      <SearchableChoices
        :model-value="language.language.value"
        :label="t('settings.dictation.findLanguage')"
        :items="languages"
        data-testid="dictation-settings"
        @update:model-value="onChooseLanguage"
      />
      <PageNote v-if="language.error.value" tone="alarm" role="alert">
        {{ language.error.value }}
      </PageNote>
    </template>
  </template>

  <SettingGroups
    :groups="section.groups ?? []"
    :previews="apis.previews ?? {}"
    :plugins="settings.plugins.value"
    :changed="settings.changed"
    @write="onWrite"
  />
  <PageNote v-if="settings.problem.value && section.groups" tone="alarm" role="alert">
    {{ settings.problem.value }}
  </PageNote>
  <ChatHistoryBlock
    v-if="section.id === 'chat-history'"
    :api="apis.chatSettings"
    @failure="emit('failure', $event)"
  />

  <ActionSheet
    v-model:open="isAppLanguageOpen"
    :title="t('settings.appearance.language')"
    :items="appLanguages"
    :current="appLanguage.choice.value"
    :cancel-label="t('settings.cancel')"
    @act="onChooseAppLanguage"
  />
  <ActionSheet
    v-model:open="isTransitionOpen"
    :title="t('settings.appearance.tabTransition')"
    :detail="t('settings.appearance.tabTransitionDetail')"
    :items="transitions"
    :current="tabTransition.isSimple.value ? 'simple' : 'standard'"
    :cancel-label="t('settings.cancel')"
    @act="onChooseTransition"
  />
</template>

<style scoped>
.section-page__problem {
  margin-block-end: 1.5rem;
}
</style>
