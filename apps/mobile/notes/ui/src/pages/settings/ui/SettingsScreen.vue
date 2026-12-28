<script setup lang="ts">
/**
 * The settings of the phone. The first page stacks what does not work, then one row for each section of
 * `sections.json` that has something to show on this phone, and every row until the settings of the plugins are read. A section page draws its own blocks, then the settings
 * the file lists, each drawn from the declaration in its plugin's manifest; a setting the file does not list is not
 * shown. The pages of the identity float their actions beside Back; Back leads to the screen the person came from.
 */
import { computed, watch } from 'vue'
import { PageFoot, PageStack, SettingsPage } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { SettingValue } from '@/entities/plugin-settings'
import { formatSubscriptionDate } from '@/entities/subscription'
import { SubscriptionThanks } from '@/features/subscription-thanks'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import type { NavigationStack } from '@/shared/model/navigationStack'
import SECTIONS from '../sections.json'
import { getRootDetails, getSyncState } from '../lib/rootDetails'
import { getSettingRows } from '../lib/settingRows'
import type { Section } from '../lib/settings'
import type { SettingsApis } from '../model/settingsApis'
import { useAccountSteps } from '../model/useAccountSteps'
import { useSettingRows } from '../model/useSettingRows'
import { useSettingsScreen } from '../model/useSettingsScreen'
import AccountSubpage from './account/AccountSubpage.vue'
import DeviceLinkPage from './account/DeviceLinkPage.vue'
import { ACCOUNT_TITLES, FOOT_ACTIONS, PAGE_TITLES, SCAN_AGAIN } from './footActions'
import RootPage from './root/RootPage.vue'
import OptionsPage from './section/OptionsPage.vue'
import SectionPage from './section/SectionPage.vue'
import SubscriptionPlans from './subscription/SubscriptionPlans.vue'
import ThemePage from './appearance/ThemePage.vue'
import { getThemeName, useThemeChoice } from '../model/themeChoice'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ apis: SettingsApis; stack: NavigationStack<string> }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ failure: [failure: ActionFailure] }>()

/* --------------------------------- State ---------------------------------- */
const screen = useSettingsScreen(props.apis, props.stack, (failure) => emit('failure', failure))
const themes = useThemeChoice(props.apis.themes)
const { nav, sync, phoneVaults, settings, subscription, problems, search } = screen
const { link } = screen.account
const account = useAccountSteps(sync, nav)
nav.onBack(endStep)
const sections = computed(() =>
  (SECTIONS as { sections: readonly Section[] }).sections.filter((one) => hasContent(one)),
)
const page = nav.page
const section = computed(() => sections.value.find((one) => one.id === page.value))
const { shown: options, getValueText } = useSettingRows(sections, settings, page)
const title = computed(() => options.value?.row.title ?? t(PAGE_TITLES[page.value] ?? section.value?.title ?? 'settings.title'))
const boughtPlan = computed(() => (page.value === 'thanks' ? subscription.plan.value : null))
const footActions = computed(() =>
  page.value === 'scan' && link.device.problem.value !== '' ? SCAN_AGAIN : getFootActions(page.value),
)
const details = computed(() => {
  const identity = props.apis.state.identity.current.value
  return getRootDetails({
    identity,
    plan: subscription.isBuying.value ? null : (subscription.plan.value ?? undefined),
    themeName: getThemeName(themes),
    syncLabel: getSyncState(identity, sync.connection.status.value !== undefined, sync.connection.label.value),
    isSearchOn: search.isOn.value,
    languageName: getValueText('app/speech.language'),
  })
})

/* --------------------------------- Hooks ---------------------------------- */
watch(
  page,
  (shown) => {
    if (shown === 'root') runInBackground(search.read(), reportFailure)
  },
  { immediate: true },
)

/* -------------------------------- Handlers -------------------------------- */
function onOpenProblem(id: string): void {
  const problem = problems.find(id)
  if (!problem) return
  if (problem.page === 'words') account.showWords()
  else if (problem.section) nav.open(problem.section)
}

function onFootAct(id: string): void {
  if (id === 'save') runInBackground(account.share(), reportFailure)
  else if (id === 'copy') runInBackground(account.copy(), reportFailure)
  else if (id === 'confirm') runInBackground(account.confirm(), reportFailure)
  else if (id === 'scan-again') runInBackground(link.scanAgain(), reportFailure)
  else if (id === 'new-vault') phoneVaults.isNaming.value = true
}

function onWrite(name: string, value: SettingValue): void {
  runInBackground(settings.writes.writeSetting(name, value), reportFailure)
}

function onKeepIdentity(): void {
  runInBackground(sync.steps.cancelRestore(), reportFailure)
}

function onScan(): void {
  runInBackground(link.scan(), reportFailure)
}

function onLink(): void {
  runInBackground(link.showCode(), reportFailure)
}

/* -------------------------------- Helpers --------------------------------- */
function endStep(): void {
  account.leave()
  if (page.value === 'link' || page.value === 'scan') link.leave()
}

function getFootActions(shown: string) {
  if (shown === 'sync' && sync.stage.value !== 'identity') return []
  return FOOT_ACTIONS[shown] ?? []
}

function hasContent(one: Section): boolean {
  if ((one.blocks ?? []).length > 0 || !settings.isKnown.value) return true
  return (one.groups ?? []).some((group) => getSettingRows(group.settings, settings.plugins.value).length > 0)
}
</script>

<template>
  <PageStack :page="page" :depth="nav.depth.value" data-testid="settings-screen">
    <SubscriptionThanks
      v-if="boughtPlan"
      :plan="boughtPlan"
      :date="formatSubscriptionDate(subscription.state.subscription.value?.date ?? '')"
      @close="stack.back"
    />
    <SettingsPage v-else :heading="title">
      <RootPage
        v-if="page === 'root'"
        :sections="sections"
        :problems="problems.shown.value"
        :details="details"
        @open="nav.open"
        @open-problem="onOpenProblem"
        @dismiss="problems.dismiss"
      />
      <DeviceLinkPage
        v-else-if="page === 'link' || page === 'scan'"
        :page="page"
        :link="link"
        v-bind="apis.camera === undefined ? {} : { camera: apis.camera }"
      />
      <AccountSubpage
        v-else-if="page in ACCOUNT_TITLES"
        :page="page"
        :words="account.words.value"
        :sync="sync"
      />
      <SubscriptionPlans v-else-if="page === 'plans'" :sub="subscription" />
      <ThemePage v-else-if="page === 'theme'" :themes="themes" />
      <OptionsPage
        v-else-if="options"
        v-bind="options"
        @write="onWrite"
      />
      <SectionPage
        v-else-if="section"
        :key="section.id"
        :section="section"
        :screen="screen"
        :apis="apis"
        :theme-name="getThemeName(themes)"
        @open="nav.open"
        @create="account.startCreate"
        @restore="account.startRestore()"
        @replace="account.startRestore(true)"
        @keep="onKeepIdentity"
        @words="account.showWords"
        @scan="onScan"
        @link="onLink"
        @open-problem="onOpenProblem"
        @failure="emit('failure', $event)"
      />
    </SettingsPage>

    <template #chrome>
      <PageFoot
        v-if="!boughtPlan"
        :back-label="t('settings.back')"
        :actions="footActions"
        @back="stack.back"
        @act="onFootAct"
      />
    </template>
  </PageStack>
</template>
