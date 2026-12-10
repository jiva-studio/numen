<script setup lang="ts">
/**
 * The "..." action of the card header and the menu it opens: change the plan, manage the subscription, unlink the key, open a legal document, export the
 * identity data, and delete the cloud data, which is marked as dangerous. Choosing an item emits it; nothing is
 * done here.
 */
import { computed, ref, useTemplateRef } from 'vue'
import {
  ArrowLeftRight,
  Download,
  Ellipsis,
  FileText,
  Unlink,
  Trash2,
  WalletCards,
} from '@lucide/vue'
import { CardAction, Menu, measureRect, type MenuItem, type Position } from '@numen/ui'
import type { LegalDocument } from '@numen/plugin-sdk'
import { WORDS as words } from '../../words'
import { DANGER_ITEM, getLegalItems } from './planItems'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{
  isExporting?: boolean
  hasAccountActions?: boolean
  canChange?: boolean
  canManage?: boolean
  canUnlink?: boolean
  legal: readonly LegalDocument[]
}>()
const emit = defineEmits<{
  (event: 'change'): void
  (event: 'manage'): void
  (event: 'unlink'): void
  (event: 'open-legal', document: LegalDocument): void
  (event: 'export'): void
  (event: 'delete'): void
}>()

/* --------------------------------- State ---------------------------------- */
const trigger = useTemplateRef<InstanceType<typeof CardAction>>('trigger')
const getTrigger = (): HTMLElement | null => {
  const element: unknown = trigger.value?.$el
  return element instanceof HTMLElement ? element : null
}

const planActions = computed<readonly MenuItem[]>(() => [
  ...(props.canChange === true ? [{ id: 'change', text: words.changePlan, group: 'plan' }] : []),
  ...(props.canManage === true
    ? [{ id: 'manage', text: words.manageSubscription, group: 'plan' }]
    : []),
  ...(props.canUnlink === true ? [{ id: 'unlink', text: words.unlinkKey, group: 'plan' }] : []),
])
const accountActions = computed<readonly MenuItem[]>(() =>
  props.hasAccountActions === true
    ? [
        {
          id: 'export',
          text: words.exportAccountData,
          group: 'safe',
          isDisabled: props.isExporting === true,
        },
        { id: 'delete', text: words.deleteCloudData, group: 'danger', component: DANGER_ITEM },
      ]
    : [],
)
const items = computed(() => [
  ...planActions.value,
  ...getLegalItems(props.legal),
  ...accountActions.value,
])

const anchor = ref<{ at: Position; wide: number } | null>(null)

/* -------------------------------- Handlers -------------------------------- */
function onToggle(): void {
  if (anchor.value !== null) {
    onClose()
    return
  }
  const box = measureRect(getTrigger())
  if (box !== undefined) anchor.value = { at: { x: box.left, y: box.bottom }, wide: box.width }
}

function onClose(): void {
  anchor.value = null
}

function onChoose(id: string): void {
  onClose()
  const legalDocument = props.legal.find((one) => `legal:${one.id}` === id)
  if (id === 'change') emit('change')
  else if (id === 'manage') emit('manage')
  else if (id === 'unlink') emit('unlink')
  else if (legalDocument !== undefined) emit('open-legal', legalDocument)
  else if (id === 'export') emit('export')
  else if (id === 'delete') emit('delete')
}
</script>

<template>
  <CardAction
    ref="trigger"
    is-primary
    is-icon-only
    :label="words.moreActions"
    aria-haspopup="menu"
    :aria-expanded="anchor !== null"
    @click="onToggle"
  >
    <Ellipsis :size="14" aria-hidden="true" />
  </CardAction>
  <Menu
    v-if="anchor"
    :items="items"
    :at="anchor.at"
    :asking="anchor.wide"
    :from="getTrigger()"
    :name="words.moreActions"
    is-open
    trigger="keyboard"
    @choose="onChoose"
    @dismiss="onClose"
  >
    <template #icon="{ id }">
      <ArrowLeftRight v-if="id === 'change'" :size="14" aria-hidden="true" />
      <WalletCards v-else-if="id === 'manage'" :size="14" aria-hidden="true" />
      <Unlink v-else-if="id === 'unlink'" :size="14" aria-hidden="true" />
      <FileText v-else-if="id.startsWith('legal:')" :size="14" aria-hidden="true" />
      <Download v-else-if="id === 'export'" :size="14" aria-hidden="true" />
      <Trash2
        v-else-if="id === 'delete'"
        class="subscription__danger"
        :size="14"
        aria-hidden="true"
      />
    </template>
  </Menu>
</template>
