<script setup lang="ts">
/**
 * The settings of the phone. The first page stacks what does not work, then one row for each section of
 * `sections.json` that has something to show on this phone, and every row until the settings of the plugins are read. A section page draws its own blocks, then the settings
 * the file lists, each drawn from the declaration in its plugin's manifest; a setting the file does not list is not
 * shown. The pages of the identity float their actions beside Back; Back on the first page closes the settings.
 */
import { computed, watch } from 'vue'
import { PageFoot, PageStack, SettingsPage } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import { DICTATION_LANGUAGES } from '@/features/dictation'
import SECTIONS from '../sections.json'
import { getRootDetails, getSyncState } from '../lib/rootDetails'
import { getSettingRows } from '../lib/settingRows'
import type { Section } from '../lib/settings'
import type { SettingsApis } from '../model/settingsApis'
import { useAccountSteps } from '../model/useAccountSteps'
import { useSettingsScreen } from '../model/useSettingsScreen'
import { WORDS } from '../words'
import AccountSubpage from './account/AccountSubpage.vue'
import DeviceLinkPage from './account/DeviceLinkPage.vue'
import { ACCOUNT_TITLES, FOOT_ACTIONS, PAGE_TITLES, SCAN_AGAIN } from './footActions'
import RootPage from './root/RootPage.vue'
import SectionPage from './section/SectionPage.vue'
import SubscriptionPlans from './subscription/SubscriptionPlans.vue'
import ThemePage from './appearance/ThemePage.vue'
import { getThemeName, useThemeChoice } from '../model/themeChoice'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{ apis: SettingsApis; start?: readonly string[] }>(),
  { start: () => [] },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: [] }>()

/* --------------------------------- State ---------------------------------- */
const screen = useSettingsScreen(props.apis, props.start)
const themes = useThemeChoice(props.apis.themes)
const { nav, sync, phoneVaults, settings, subscription, problems, search } = screen
const { link } = screen.account
const account = useAccountSteps(sync, nav, subscription.purchase.backup)
const sections = computed(() =>
  (SECTIONS as { sections: readonly Section[] }).sections.filter((one) => hasContent(one)),
)
const page = nav.page
const section = computed(() => sections.value.find((one) => one.id === page.value))
const title = computed(() => PAGE_TITLES[page.value] ?? section.value?.title ?? WORDS.settings)
const footActions = computed(() =>
  page.value === 'scan' && link.device.problem.value !== '' ? SCAN_AGAIN : getFootActions(page.value),
)
const details = computed(() => {
  const identity = props.apis.state.identity.current.value
  return getRootDetails({
    identity,
    plan: subscription.state.subscription.value === null ? null : (subscription.plan.value ?? undefined),
    themeName: getThemeName(themes),
    syncLabel: getSyncState(identity, sync.connection.status.value !== undefined, sync.connection.label.value),
    isSearchOn: search.isOn.value,
    languageName: getLanguageName(props.apis.language.language.value),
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
function onBack(): void {
  if (nav.depth.value === 0) {
    emit('close')
    return
  }
  account.leave()
  if (page.value === 'link' || page.value === 'scan') link.leave()
  nav.back()
}

function onOpenProblem(id: string): void {
  const problem = problems.find(id)
  if (!problem) return
  if (page.value !== problem.section) nav.open(problem.section)
  if (problem.page === 'words') account.showWords()
}

function onFootAct(id: string): void {
  if (id === 'save') runInBackground(account.share(), reportFailure)
  else if (id === 'copy') runInBackground(account.copy(), reportFailure)
  else if (id === 'confirm') runInBackground(account.confirm(), reportFailure)
  else if (id === 'scan-again') runInBackground(link.scanAgain(), reportFailure)
  else if (id === 'new-vault') phoneVaults.isNaming.value = true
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
function getFootActions(shown: string) {
  if (shown === 'sync' && sync.stage.value !== 'identity') return []
  return FOOT_ACTIONS[shown] ?? []
}

function hasContent(one: Section): boolean {
  if ((one.blocks ?? []).length > 0 || !settings.isKnown.value) return true
  return (one.groups ?? []).some((group) => getSettingRows(group.settings, settings.plugins.value).length > 0)
}

function getLanguageName(code: string): string {
  return DICTATION_LANGUAGES.find(([id]) => id === code)?.[1] ?? WORDS.automatic
}
</script>

<template>
  <PageStack :page="page" :depth="nav.depth.value" data-testid="settings-screen">
    <SettingsPage :heading="title">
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
      <SubscriptionPlans v-else-if="page === 'plans'" :sub="subscription" @open-words="account.showWords" />
      <ThemePage v-else-if="page === 'theme'" :themes="themes" />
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
        @scan="onScan"
        @link="onLink"
        @open-words="account.showWords"
        @open-problem="onOpenProblem"
      />
    </SettingsPage>

    <template #chrome>
      <PageFoot
        :back-label="WORDS.back"
        :actions="footActions"
        @back="onBack"
        @act="onFootAct"
      />
    </template>
  </PageStack>
</template>
