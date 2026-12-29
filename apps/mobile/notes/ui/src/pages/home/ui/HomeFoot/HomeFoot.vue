<script setup lang="ts">
/**
 * The foot of the home screen: the floating bar, and above it one card: the files a search on the plex finds with the
 * button that makes `newNote`, the choice of what that note is to the focus while `newNote` waits for it, or the answer
 * the agent gave outside its chat, with a button for each of its actions and OK after them. The avatar of the vault
 * opens the vaults; `naming` turns the field of the search into the one that asks for the name of a vault, with its
 * button in the card; on a page the bar offers Back, and Edit or Done for a note; a chat has Back in the message field.
 * `resize` gives the height of the foot in pixels.
 */
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useWholeViewport } from '@numen/ui'
import { AnswerCard, FloatingBar, RiseTransition } from '@numen/mobile-ui'
import type { NoteRole } from '@/entities/note'
import type { SearchScope } from '@/entities/file'
import type { ChatTarget } from '@/features/agent-chat'
import { getVaultAvatar } from '@/entities/vault'
import {
  getActionButtons,
  getReplyLinkPieces,
  isExternalReplyLink,
  readReplyDestination,
} from '@/features/agent-chat'
import { NoteRoleChoice } from '@/features/note-create'
import { VaultNameCard, type VaultNaming } from '@/features/vault-switch'
import { t } from '@/shared/lib/t'
import { getBarWords } from '../../lib/barWords'
import { useBarField } from '../../model/useBarField'
import { VIEWS } from '../../model/screens'
import ChatBack from '../ChatBack/ChatBack.vue'
import PageButtons from '../PageButtons/PageButtons.vue'
import SearchResults from '../SearchResults/SearchResults.vue'
import type { HomeFootProps } from './HomeFoot.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<HomeFootProps>()

const view = defineModel<string>('view', { default: 'plex' })
const query = defineModel<string>('query', { default: '' })
const isSearching = defineModel<boolean>('searching', { default: false })
const message = defineModel<string>('message', { default: '' })
const naming = defineModel<VaultNaming | null>('naming', { default: null })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  'open-item': [path: string]
  'create-note': []
  'choose-role': [role: NoteRole]
  'open-answer': []
  'follow-link': [path: string]
  'follow-chat': [href: string]
  'search-target': [target: ChatTarget]
  'search-scope': [scope: SearchScope]
  'search-scroll': [offset: number]
  'dismiss-answer': []
  'undo-answer': []
  'open-vaults': []
  send: [text: string]
  record: [step: 'start' | 'stop' | 'cancel']
  back: []
  edit: []
  resize: [height: number]
}>()

/* --------------------------------- State ---------------------------------- */
const { viewport } = useWholeViewport(useTemplateRef<HTMLElement>('foot'))
const isComposing = ref(false)
const { vaultName, words, fieldText, isFieldOpen } = useBarField(
  { naming, query, isSearching },
  () => getBarWords(props.vault.name, view.value, props.page.kind, props.newNote.isNaming),
)
const avatar = computed(() => ({
  ...getVaultAvatar(props.vault.id, props.vault.name),
  label: t('home.switchVault', { vault: props.vault.name }),
}))
const isPlexSearch = computed(
  () =>
    view.value === 'plex' &&
    props.page.kind === 'none' &&
    isSearching.value &&
    query.value.trim() !== '',
)

const answerStep = computed(() => {
  if (!props.answer) return ''
  return props.answer.step || (props.answer.text ? t('chat.agent') : t('chat.waitingForAnswer'))
})
const answerButtons = computed(() => {
  const buttons = getActionButtons(props.answer?.actions ?? [])
  return buttons.length > 0 ? [...buttons, { id: 'ok', text: t('common.ok'), isMain: true }] : []
})
const answerLinks = computed(() => getReplyLinkPieces(props.answer?.text ?? '', props.files))

/* --------------------------------- Hooks ---------------------------------- */
watch(viewport, ({ height }) => emit('resize', height))

/* -------------------------------- Handlers -------------------------------- */
function onFollow(href: string, press: MouseEvent): void {
  if (isExternalReplyLink(href)) return
  press.preventDefault()
  const target = readReplyDestination(href, props.files)
  if (target.kind === 'file') emit('follow-link', target.path)
  if (target.kind === 'chat' || target.kind === 'invalid') emit('follow-chat', href)
}

function onLeaveMessage(): void {
  isComposing.value = false
}

function onAct(id: string): void {
  if (id === 'undo') emit('undo-answer')
  if (id === 'ok') emit('dismiss-answer')
}

function onChooseRole(role: NoteRole): void {
  emit('choose-role', role)
}

function onSend(text: string): void {
  emit('send', text)
}

function onRecord(step: 'start' | 'stop' | 'cancel'): void {
  emit('record', step)
}
</script>

<template>
  <div ref="foot" class="home-foot">
    <div
      v-if="isComposing && page.kind !== 'chat'"
      class="home-foot__veil"
      @click="onLeaveMessage"
    />
    <RiseTransition mode="out-in">
      <VaultNameCard
        v-if="naming && vaultName.button.value"
        key="vault-name"
        :kind="naming.kind"
        :button="vaultName.button.value"
        @apply="vaultName.apply"
      />
      <NoteRoleChoice
        v-else-if="isPlexSearch && newNote.isChoosing"
        key="roles"
        :title="newNote.title"
        :linked-title="newNote.linkedTitle"
        @choose="onChooseRole"
      />
      <SearchResults
        v-else-if="isPlexSearch"
        key="found"
        :files="files"
        :query="query"
        :text-hits="textSearch.hits"
        :groups="textSearch.groups"
        :is-search-pending="textSearch.isPending"
        :downloading="textSearch.downloading"
        :new-title="newNote.title"
        @open="emit('open-item', $event)"
        @create="emit('create-note')"
        @scope="emit('search-scope', $event)"
        @target="emit('search-target', $event)"
        @scroll="emit('search-scroll', $event)"
      />
      <AnswerCard
        v-else-if="answer && !naming"
        key="answer"
        :title="answer.note ?? t('chat.agent')"
        :text="answer.text"
        :links="answerLinks"
        :step="answerStep"
        :is-running="answer.isRunning"
        :open-label="t('chat.openChat')"
        :actions="answerButtons"
        @open="emit('open-answer')"
        @follow="onFollow"
        @dismiss="emit('dismiss-answer')"
        @act="onAct"
      />
    </RiseTransition>
    <FloatingBar
      v-model:view="view"
      v-model:query="fieldText"
      v-model:searching="isFieldOpen"
      v-model:message="message"
      v-model:composing="isComposing"
      :views="VIEWS"
      :avatar="avatar"
      :words="words"
      :has-page="page.kind !== 'none'"
      :is-pinned="page.kind === 'chat'"
      :device="device"
      @open-avatar="emit('open-vaults')"
      @enter="vaultName.apply"
      @send="onSend"
      @record="onRecord"
    >
      <template v-if="page.kind === 'chat'" #lead>
        <ChatBack @click="emit('back')" />
      </template>
      <template #page>
        <PageButtons
          :is-note="page.kind === 'note'"
          :is-editing="page.isEditing"
          @back="emit('back')"
          @edit="emit('edit')"
        />
      </template>
    </FloatingBar>
  </div>
</template>

<style scoped>
.home-foot {
  position: absolute;
  z-index: 6;
  inset-inline: 0;
  inset-block-end: 0;
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  box-sizing: border-box;
  max-block-size: calc(100% - 1.5rem);
  padding-block-start: var(--numen-float-fade);
  background: linear-gradient(transparent, var(--numen-surface) 60%);
  pointer-events: none;
}

.home-foot > * {
  pointer-events: auto;
}

.home-foot > :not(:last-child) {
  min-block-size: 0;
  margin-inline: 0.75rem;
}

/* Covers the screen under the card and the bar: a tap there only closes the message. */
.home-foot > .home-foot__veil {
  position: absolute;
  z-index: -1;
  inset-inline: 0;
  inset-block-end: 0;
  block-size: 100dvh;
  margin: 0;
}
</style>
