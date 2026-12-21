<script setup lang="ts">
/**
 * The settings of the phone. The first page stacks what does not work, then one row for each section of
 * `sections.json` that has something to show on this phone. A section page draws its own blocks, then the settings
 * the file lists, each drawn from the declaration in its plugin's manifest; a setting the file does not list is not
 * shown. The pages of the identity float their actions beside Back; Back on the first page closes the settings.
 */
import { computed, shallowRef, watch } from 'vue'
import { PageFoot, PageStack, SettingsPage } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import { DICTATION_LANGUAGES } from '@/features/dictation'
import SECTIONS from '../sections.json'
import { getRootDetails } from '../lib/rootDetails'
import { getSettingRows } from '../lib/settingRows'
import type { Section } from '../lib/settings'
import type { SettingsApis } from '../model/settingsApis'
import { useAccountSteps } from '../model/useAccountSteps'
import { useSettingsScreen } from '../model/useSettingsScreen'
import { WORDS } from '../words'
import AccountSubpage from './account/AccountSubpage.vue'
import { ACCOUNT_TITLES, FOOT_ACTIONS } from './footActions'
import RootPage from './root/RootPage.vue'
import SectionPage from './section/SectionPage.vue'
import SubscriptionPlans from './subscription/SubscriptionPlans.vue'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{ apis: SettingsApis; vaultName: string; start?: readonly string[] }>(),
  { start: () => [] },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: [] }>()

/* --------------------------------- State ---------------------------------- */
const screen = useSettingsScreen(props.apis, props.start)
const { nav, sync, settings, subscription, problems } = screen
const account = useAccountSteps(sync, nav)
const isSearchOn = shallowRef<boolean | undefined>()
const sections = computed(() =>
  (SECTIONS as { sections: readonly Section[] }).sections.filter((one) => hasContent(one)),
)
const page = nav.page
const section = computed(() => sections.value.find((one) => one.id === page.value))
const title = computed(() => {
  if (page.value === 'plans') return WORDS.changePlan
  return ACCOUNT_TITLES[page.value] ?? section.value?.title ?? WORDS.settings
})
const details = computed(() =>
  getRootDetails({
    identity: sync.phoneIdentity.value,
    plan: subscription.plan.value,
    isSimpleTransition: props.apis.tabTransition.isSimple.value,
    syncLabel: sync.connection.label.value,
    isSearchOn: isSearchOn.value,
    languageName: getLanguageName(props.apis.language.language.value),
  }),
)

/* --------------------------------- Hooks ---------------------------------- */
watch(
  page,
  (shown) => {
    if (shown === 'root') runInBackground(readSearch(), reportFailure)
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
  nav.back()
}

function onOpenProblem(id: string): void {
  const problem = problems.find(id)
  if (!problem) return
  if (page.value !== problem.section) nav.open(problem.section)
  if (problem.page === 'words') runInBackground(account.openWords(), reportFailure)
}

function onFootAct(id: string): void {
  if (id === 'save') runInBackground(account.share(), reportFailure)
  else if (id === 'copy') runInBackground(account.copy(), reportFailure)
  else if (id === 'confirm') runInBackground(account.confirm(), reportFailure)
}

/* -------------------------------- Helpers --------------------------------- */
function hasContent(one: Section): boolean {
  if ((one.blocks ?? []).length > 0) return true
  return (one.groups ?? []).some((group) => getSettingRows(group.settings, settings.plugins.value).length > 0)
}

function getLanguageName(code: string): string {
  return DICTATION_LANGUAGES.find(([id]) => id === code)?.[1] ?? WORDS.automatic
}

async function readSearch(): Promise<void> {
  isSearchOn.value = (await props.apis.search.read())?.isOn
}
</script>

<template>
  <PageStack :page="page" :depth="nav.depth.value" data-testid="settings-screen">
    <SettingsPage :title="title">
      <RootPage
        v-if="page === 'root'"
        :sections="sections"
        :problems="problems.shown.value"
        :details="details"
        @open="nav.open"
        @open-problem="onOpenProblem"
        @dismiss="problems.dismiss"
      />
      <AccountSubpage
        v-else-if="page in ACCOUNT_TITLES"
        :page="page"
        :words="account.words.value"
        :sync="sync"
      />
      <SubscriptionPlans v-else-if="page === 'plans'" :sub="subscription" />
      <SectionPage
        v-else-if="section"
        :key="section.id"
        :section="section"
        :screen="screen"
        :apis="apis"
        :vault-name="vaultName"
        @open="nav.open"
        @create="account.startCreate"
        @restore="account.startRestore"
        @open-problem="onOpenProblem"
      />
    </SettingsPage>

    <template #chrome>
      <PageFoot
        :back-label="WORDS.back"
        :actions="FOOT_ACTIONS[page] ?? []"
        @back="onBack"
        @act="onFootAct"
      />
    </template>
  </PageStack>
</template>
