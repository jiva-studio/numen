<script setup lang="ts">
/**
 * The vault the core opened, in three tabs: Notes, Plex and Files.
 *
 * Opens the vault's opening note once the note client is ready. The `notes`, `plex` and `files` slots draw their tab
 * with `open`, which opens the note at a path, and `lastPath`, the note opened last. The `note` slot draws the note with
 * its path, editor and `close` handler. The top of the Notes tab names the vault, which emits `open-vaults`, and has
 * the action "Numen Sync", which emits `open-sync`. A note named in `requested` is opened, and each note
 * opened is emitted as `focus`.
 */
import { computed, watch } from 'vue'
import {
  IonContent,
  IonLabel,
  IonProgressBar,
  IonTab,
  IonTabBar,
  IonTabButton,
  IonTabs,
  IonToast,
} from '@ionic/vue'
import type { NoteApi } from '@/entities/note'
import { useVault } from '../model/useVault'
import VaultHeader from './VaultHeader.vue'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{
    notes: NoteApi | null
    isStarting?: boolean
    startError?: string
    requested?: { readonly path: string } | null
    vaultName?: string
  }>(),
  {
    isStarting: false,
    startError: '',
    requested: null,
    vaultName: '',
  },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  'clear-start-error': []
  'open-sync': []
  'open-vaults': []
  focus: [path: string]
}>()

/* --------------------------------- State ---------------------------------- */
const ERROR_TOAST_DURATION_MS = 6000
const { errorMessage, editingPath, lastPath, editor } = useVault(() => props.notes)
const displayedError = computed(() => props.startError || errorMessage.value)

watch(
  () => props.requested,
  (next) => {
    if (next) editingPath.value = next.path
  },
)
watch(lastPath, (path) => {
  if (path !== null) emit('focus', path)
})

/* -------------------------------- Handlers -------------------------------- */
function onOpenNote(path: string): void {
  editingPath.value = path
}

function onCloseNote(): void {
  editingPath.value = null
}

function onDismissError(): void {
  errorMessage.value = ''
  emit('clear-start-error')
}
</script>

<template>
  <IonTabs>
    <IonTab tab="notes" class="ion-page">
      <VaultHeader :vault-name="vaultName" @open-sync="emit('open-sync')" @open-vaults="emit('open-vaults')" />
      <IonContent>
        <IonProgressBar v-if="isStarting" type="indeterminate" />
        <slot v-if="notes" name="notes" :open="onOpenNote" :last-path="lastPath" />
      </IonContent>
    </IonTab>
    <IonTab tab="plex" class="ion-page">
      <IonContent :scroll-y="false">
        <slot v-if="notes" name="plex" :open="onOpenNote" :last-path="lastPath" />
      </IonContent>
    </IonTab>
    <IonTab tab="files" class="ion-page">
      <IonContent>
        <slot v-if="notes" name="files" :open="onOpenNote" :last-path="lastPath" />
      </IonContent>
    </IonTab>
    <IonTabBar slot="bottom">
      <IonTabButton tab="notes" data-testid="tab-notes">
        <IonLabel>{{ WORDS.notes }}</IonLabel>
      </IonTabButton>
      <IonTabButton tab="plex" data-testid="tab-plex">
        <IonLabel>{{ WORDS.plex }}</IonLabel>
      </IonTabButton>
      <IonTabButton tab="files" data-testid="tab-files">
        <IonLabel>{{ WORDS.files }}</IonLabel>
      </IonTabButton>
    </IonTabBar>
  </IonTabs>
  <IonToast
    :is-open="!!displayedError"
    :message="displayedError"
    color="danger"
    :duration="ERROR_TOAST_DURATION_MS"
    data-testid="error"
    @did-dismiss="onDismissError"
  />
  <!-- The note is put under the body: an editor keeps whichever root it was
       built in, and every wrapper of the framework has one of its own. -->
  <Teleport to="body">
    <slot
      v-if="editingPath && editor"
      name="note"
      :path="editingPath"
      :editor="editor"
      :close="onCloseNote"
    />
  </Teleport>
</template>
