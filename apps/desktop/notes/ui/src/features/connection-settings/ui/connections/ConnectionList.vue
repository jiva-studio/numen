<script setup lang="ts">
/**
 * The group of the connections page: a row for each connection, and the Add button in the group header.
 */
import { computed, useTemplateRef } from 'vue'
import { Plus } from '@lucide/vue'
import { CardActions, IslandCard, type CardActionItem } from '@numen/ui'
import type { ConnectionInfo, ConnectionTypeInfo } from '@/entities/connection'
import { t } from '@/shared/lib/t'
import ConnectionRow from './ConnectionRow.vue'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{
  connections: readonly ConnectionInfo[]
  types: readonly ConnectionTypeInfo[]
  hasType: boolean
}>()

const emit = defineEmits<{
  (e: 'edit', connection: ConnectionInfo, opener: HTMLElement): void
  (e: 'add'): void
}>()

defineExpose({ focusAdd, focusRow })

/* --------------------------------- State ---------------------------------- */
const group = useTemplateRef<InstanceType<typeof IslandCard>>('group')
const list = useTemplateRef<HTMLElement>('list')
const actions = computed<readonly CardActionItem[]>(() => [
  {
    id: 'add',
    label: t('connections.add'),
    icon: Plus,
    isDisabled: !props.hasType,
    isPrimary: true,
    isLabelKept: true,
  },
])

/* -------------------------------- Handlers -------------------------------- */
function onAdd(): void {
  emit('add')
}

/* -------------------------------- Helpers --------------------------------- */
function getType(connection: ConnectionInfo): ConnectionTypeInfo | undefined {
  return props.types.find((one) => one.id === connection.typeId)
}

function getAddButton(): HTMLElement | null {
  const element: unknown = group.value?.$el
  if (!(element instanceof HTMLElement)) return null
  return element.querySelector<HTMLElement>(`header button[aria-label="${t('connections.add')}"]`)
}

function focusAdd(): void {
  getAddButton()?.focus()
}

function focusRow(at: number): void {
  const rows = Array.from(list.value?.children ?? [])
  const element = rows[at] ?? rows[at - 1] ?? getAddButton()
  if (element instanceof HTMLElement) element.focus()
}
</script>

<template>
  <IslandCard ref="group" :title="t('connections.title')">
    <template #aside>
      <CardActions :items="actions" :more-label="t('common.moreActions')" @choose="onAdd" />
    </template>
    <div ref="list" role="list" class="connection-list__rows">
      <ConnectionRow
        v-for="connection in connections"
        :key="connection.id"
        :connection="connection"
        :type="getType(connection)"
        @edit="(opener) => emit('edit', connection, opener)"
      />
    </div>
  </IslandCard>
</template>

<style scoped>
.connection-list__rows {
  display: flex;
  flex-direction: column;
  margin: calc(-1 * var(--numen-card-inset)) calc(-1 * var(--numen-card-pad));
}
</style>
