<script setup lang="ts">
/**
 * The bar at the top of a window: the entries of `titleBar.commands`, the title, the entries of
 * `titleBar.status` and the window buttons, over an area that moves the window. The title opens the
 * list of vaults. When the room is short, the commands go into the menu button and the views are
 * hidden from the end of the bar.
 */
import { computed, shallowRef, useTemplateRef, watch } from 'vue'
import { Cloud, Ellipsis, Folder } from '@lucide/vue'
import { SearchableListPopup } from '@numen/ui'
import { SLOT } from '@numen/plugin-sdk'
import { CORNER_INSET, getControls, getControlsRoom } from '../lib/frame'
import { getTitleParts } from '../lib/title'
import { TITLE_LEFT_MAX_WIDTH, TITLE_MIN_WIDTH } from '../lib/layout'
import { t } from '../lib/t'
import { useVaultList } from '../model/useVaultList'
import MacButtonsInset from './frame/MacButtonsInset.vue'
import WindowControls from './frame/WindowControls.vue'
import WindowDragArea from './frame/WindowDragArea.vue'
import TitleBarMenuButton from './TitleBarMenuButton.vue'
import TitleBarSlot from './TitleBarSlot.vue'
import TitleBarTitle from './TitleBarTitle.vue'
import { getFitKey, useBarFit, type BarRow } from './useBarFit'
import { useToolbarFocus } from './useToolbarFocus'
import './frame/frame.css'
import './titleBar.css'
import type { TitleBarProps } from './TitleBar.types'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<TitleBarProps>(), {
  platform: 'windows',
  buttons: 'windows',
  vaultPosition: 'center',
  isMaximized: false,
  isFullscreen: false,
  vaults: () => ({ vaults: [], current: null }),
  commands: () => [],
  status: () => [],
  canCreateVault: false,
  listItems: () => Promise.resolve([]),
})

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'minimize-window'): void
  (event: 'toggle-maximize-window'): void
  (event: 'close-window'): void
  /** A command was picked; with `itemId`, the id of the item picked. */
  (
    event: 'run-command',
    command: string,
    itemId?: string,
    values?: Readonly<Record<string, string>>,
  ): void
  /** A vault that is not the current one was chosen. */
  (event: 'switch-vault', id: string): void
  /** The last row of the list, which creates a vault, was chosen. */
  (event: 'create-vault'): void
}>()

/* --------------------------------- State ---------------------------------- */
const controls = computed(() => getControls(props.platform, props.buttons))
const start = useTemplateRef<HTMLElement>('start')
const title = computed(() =>
  getTitleParts(props.appName, props.vaults.current?.name ?? '', props.vaultPosition),
)
const isVaultAtLeft = computed(
  () => props.vaultPosition === 'left' && props.vaults.current !== null,
)

const rows = computed<readonly BarRow[]>(() => [
  { prefix: SLOT.titleBarCommands, entries: props.commands },
  { prefix: SLOT.titleBarStatus, entries: props.status },
])
const room = computed(() => getControlsRoom(controls.value, props.isFullscreen))
const { fit, overflow } = useBarFit(
  start,
  () => rows.value,
  () =>
    room.value.lead +
    room.value.trail +
    (props.vaultPosition === 'left' ? TITLE_LEFT_MAX_WIDTH : TITLE_MIN_WIDTH),
)
const { onKeydown, onFocusin } = useToolbarFocus(start)

const trigger = shallowRef<HTMLElement | null>(null)
const localIds = computed(() => new Set(props.vaults.vaults.map(({ id }) => id)))
const sizes = computed(
  () => new Map((props.vaults.cloud ?? []).map(({ id, detail }) => [id, detail])),
)
const { hasVaults, isListOpen, popup, emojis, toggle, select, close } = useVaultList({
  trigger,
  getVaults: () => props.vaults,
  canCreate: () => props.canCreateVault,
  onCreate: () => emit('create-vault'),
  onSwitch: (id) => emit('switch-vault', id),
})

/* --------------------------------- Hooks ---------------------------------- */
watch(() => props.vaultPosition, close)

/* -------------------------------- Handlers -------------------------------- */
function onDoubleClick(event: MouseEvent): void {
  if (event.target instanceof Element && event.target.closest('button, [data-title-bar-entry]')) {
    return
  }
  emit('toggle-maximize-window')
}

function onRunCommand(
  command: string,
  itemId?: string,
  values?: Readonly<Record<string, string>>,
): void {
  if (values) emit('run-command', command, itemId, values)
  else if (itemId === undefined) emit('run-command', command)
  else emit('run-command', command, itemId)
}
</script>

<template>
  <WindowDragArea
    class="title-bar"
    data-title-bar
    :data-controls="controls"
    :style="{
      '--title-bar-lead': `${room.lead}px`,
      '--title-bar-trail': `${room.trail}px`,
      '--title-bar-corner-inset': CORNER_INSET,
      '--title-bar-left-title-max': `${TITLE_LEFT_MAX_WIDTH}px`,
    }"
    @dblclick="onDoubleClick"
  >
    <MacButtonsInset
      v-if="controls === 'native-mac'"
      class="title-bar__inset"
      :is-fullscreen="isFullscreen"
    />

    <WindowControls
      v-if="controls === 'mac'"
      look="mac"
      :is-maximized="isMaximized"
      @minimize-window="emit('minimize-window')"
      @toggle-maximize-window="emit('toggle-maximize-window')"
      @close-window="emit('close-window')"
    />

    <div
      ref="start"
      class="title-bar__start"
      data-title-bar-start
      role="toolbar"
      :aria-label="t('bar.name')"
      @keydown="onKeydown"
      @focusin="onFocusin"
    >
      <div class="title-bar__lead" data-title-bar-lead>
        <TitleBarTitle
          v-if="isVaultAtLeft"
          class="title-bar__title--left"
          :title="title"
          :has-vaults="hasVaults"
          :is-list-open="isListOpen"
          @toggle="toggle"
          @trigger-change="(el) => (trigger = el)"
        />
        <TitleBarSlot
          :name="SLOT.titleBarCommands"
          :entries="commands"
          :get-key="(entry) => getFitKey(SLOT.titleBarCommands, entry)"
          :hidden="fit.hidden"
          :platform="platform"
          :list-items="listItems"
          :report-error="reportError"
          @run-command="onRunCommand"
        />

        <TitleBarMenuButton
          v-if="fit.overflow.length > 0"
          :entries="overflow"
          :label="t('bar.more')"
          :icon="Ellipsis"
          data-title-bar-more
          :list-items="listItems"
          :report-error="reportError"
          @run-command="onRunCommand"
        />
      </div>

      <div class="title-bar__middle" data-title-bar-middle>
        <TitleBarTitle
          v-if="vaultPosition === 'center'"
          :title="title"
          :has-vaults="hasVaults"
          :is-list-open="isListOpen"
          @toggle="toggle"
          @trigger-change="(el) => (trigger = el)"
        />
        <span v-else class="title-bar__title" data-title-bar-app>{{ appName }}</span>
      </div>

      <div class="title-bar__trail" data-title-bar-trail>
        <TitleBarSlot
          :name="SLOT.titleBarStatus"
          :entries="status"
          :get-key="(entry) => getFitKey(SLOT.titleBarStatus, entry)"
          :hidden="fit.hidden"
          :platform="platform"
          :list-items="listItems"
          :report-error="reportError"
          @run-command="onRunCommand"
        />
      </div>
    </div>

    <SearchableListPopup
      v-if="isListOpen"
      v-bind="popup"
      :words="{
        label: t('vaults.switch'),
        placeholder: t('vaults.search'),
        empty: t('vaults.none'),
      }"
      :from="trigger"
      @select="select"
      @close="close"
    >
      <template #leading="{ item }">
        <span
          v-if="emojis.has(item.id)"
          class="title-bar__vault-icon title-bar__vault-emoji"
          aria-hidden="true"
        >
          {{ emojis.get(item.id) }}
        </span>
        <Cloud
          v-else-if="item.group === t('vaults.cloud')"
          class="title-bar__vault-icon"
          aria-hidden="true"
        />
        <Folder
          v-else-if="localIds.has(item.id)"
          class="title-bar__vault-icon"
          aria-hidden="true"
        />
      </template>
      <template #trailing="{ item }">
        <span v-if="sizes.get(item.id)" class="title-bar__vault-size">
          {{ sizes.get(item.id) }}
        </span>
      </template>
    </SearchableListPopup>

    <WindowControls
      v-if="controls === 'windows'"
      look="windows"
      :is-maximized="isMaximized"
      @minimize-window="emit('minimize-window')"
      @toggle-maximize-window="emit('toggle-maximize-window')"
      @close-window="emit('close-window')"
    />
  </WindowDragArea>
</template>
