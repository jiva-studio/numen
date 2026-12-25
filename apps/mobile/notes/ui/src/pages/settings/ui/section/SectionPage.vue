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
import type { SettingsApis } from '../../model/settingsApis'
import type { SettingsScreenState } from '../../model/useSettingsScreen'
import type { Section } from '../../lib/settings'
import { WORDS } from '../../words'
import AccountPage from '../account/AccountPage.vue'
import DarkModeRow from '../appearance/DarkModeRow.vue'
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
  'open-problem': [id: string]
  failure: [failure: ActionFailure]
}>()

/* --------------------------------- State ---------------------------------- */
const { settings, sync, subscription, problems } = props.screen
const { writes } = settings
const { tabTransition, language } = props.apis
const isTransitionOpen = ref(false)
const shownProblems = computed(() =>
  problems.shown.value.filter((one) => one.section === props.section.id),
)
const hasNoIdentity = computed(() => props.apis.state.identity.current.value === null)
const languages = [
  { id: 'auto', text: WORDS.automatic },
  ...DICTATION_LANGUAGES.map(([id, text]) => ({ id, text })),
]
const transitions = [
  { id: 'standard', text: WORDS.standard },
  { id: 'simple', text: WORDS.simple },
]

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
    :close-label="WORDS.dismiss"
    :is-static="!problem.page"
    @open="emit('open-problem', problem.id)"
    @dismiss="problems.dismiss(problem.id)"
  />

  <template v-for="block in section.blocks ?? []" :key="block">
    <AccountPage
      v-if="block === 'account'"
      :identity="sync.phoneIdentity.value"
      :has-no-identity="hasNoIdentity"
      :is-replace-asked="sync.stage.value === 'replace'"
      :devices="screen.account.devices"
      :cloud-data="screen.account.cloudData"
      @create="emit('create')"
      @restore="emit('restore')"
      @scan="emit('scan')"
      @link="emit('link')"
      @replace="emit('replace')"
      @keep="emit('keep')"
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
    <SettingsGroup v-else-if="block === 'theme'">
      <ValueRow
        :title="WORDS.theme"
        :value="themeName"
        data-testid="theme"
        @open="emit('open', 'theme')"
      />
      <DarkModeRow
        :mode="apis.themes?.mode.value ?? 'system'"
        :is-disabled="!apis.themes"
        @choose="apis.themes?.chooseMode"
      />
    </SettingsGroup>
    <template v-else-if="block === 'tabTransition'">
      <SettingsGroup>
        <ValueRow
          :title="WORDS.tabTransition"
          :detail="WORDS.tabTransitionDetail"
          :value="tabTransition.isSimple.value ? WORDS.simple : WORDS.standard"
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
        :label="WORDS.findLanguage"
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
    v-model:open="isTransitionOpen"
    :title="WORDS.tabTransition"
    :detail="WORDS.tabTransitionDetail"
    :items="transitions"
    :current="tabTransition.isSimple.value ? 'simple' : 'standard'"
    :cancel-label="WORDS.cancel"
    @act="onChooseTransition"
  />
</template>

<style scoped>
.section-page__problem {
  margin-block-end: 1.5rem;
}
</style>
