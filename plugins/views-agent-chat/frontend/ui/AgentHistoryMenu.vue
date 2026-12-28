<script setup lang="ts">
import { Button, Dialog, Menu } from '@numen/ui'
import { ArrowDownWideNarrow, Clock, MessageSquare, Pencil, Plus, Trash2 } from '@lucide/vue'
import { useTemplateRef, watch } from 'vue'
import type { useHistoryActions } from '../model/useHistoryActions'
import { t } from '../lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ actions: ReturnType<typeof useHistoryActions> }>()

/* --------------------------------- State ---------------------------------- */
const { menu, selected, items, onChoose, editor } = props.actions
const { dialog, title, error, isSaving, onCancel, onConfirm } = editor
const icons = {
  new: Plus,
  rename: Pencil,
  delete: Trash2,
  sort: ArrowDownWideNarrow,
  lastMessageAt: MessageSquare,
  lastModifiedAt: Clock,
}
const input = useTemplateRef<HTMLInputElement>('input')

/* --------------------------------- Hooks ---------------------------------- */
watch(input, (field) => field?.select(), { flush: 'post' })
</script>

<template>
  <Menu
    v-if="menu.anchor.value"
    is-open
    :name="selected?.title ?? t('history.chats')"
    :at="menu.anchor.value"
    :items="items"
    @choose="onChoose"
    @dismiss="menu.close"
  >
    <template #icon="{ id }">
      <component :is="icons[id as keyof typeof icons]" :size="16" aria-hidden="true" />
    </template>
  </Menu>
  <Dialog
    v-if="dialog"
    size="sm"
    is-form
    :close-label="t('history.close')"
    :label="dialog === 'rename' ? t('history.rename') : t('history.deleteChat')"
    :tone="dialog === 'delete' ? 'danger' : 'default'"
    @cancel="onCancel"
    @submit="onConfirm"
  >
    <input
      v-if="dialog === 'rename'"
      ref="input"
      v-model="title"
      class="chat-title ring-numen rounded-node bg-field text-ink"
      :aria-label="t('history.rename')"
      :disabled="isSaving"
    />
    <template v-else>
      <p>{{ selected?.title }}</p>
      <p>{{ t('history.deleteQuestion') }}</p>
    </template>
    <p v-if="error" role="alert">{{ error }}</p>
    <template #actions>
      <Button type="button" variant="ghost" :disabled="isSaving" @click="onCancel">
        {{ t('history.cancel') }}
      </Button>
      <Button
        type="submit"
        :variant="dialog === 'delete' ? 'danger' : 'solid'"
        :disabled="isSaving || (dialog === 'rename' && !title.trim())"
      >
        {{ dialog === 'delete' ? t('history.deleteChat') : t('history.save') }}
      </Button>
    </template>
  </Dialog>
</template>

<style scoped>
.chat-title {
  inline-size: 100%;
  border: 1px solid var(--numen-panel-border);
  padding: 0.55rem 0.85rem;
  outline: none;
}
</style>
