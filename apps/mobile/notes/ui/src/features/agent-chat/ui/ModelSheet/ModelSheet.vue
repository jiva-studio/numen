<script setup lang="ts">
/**
 * The sheet of the models the agent answers with, the one in use marked. A choice is emitted as `choose`; `open`
 * reads the list again each time the sheet opens.
 */
import { computed } from 'vue'
import { ChoiceSheet } from '@numen/mobile-ui'
import type { AgentModel } from '../../lib/chat'
import { getModelId, getModelSections } from '../../lib/models'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  models: readonly AgentModel[]
  inUse: AgentModel | null
  isLoading: boolean
  problem: string
}>()

const isOpen = defineModel<boolean>('open', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ choose: [model: AgentModel] }>()

/* --------------------------------- State ---------------------------------- */
const sections = computed(() =>
  props.models.length ? getModelSections(props.models, props.inUse, WORDS.model) : [],
)
const status = computed(() =>
  props.isLoading ? WORDS.loadingModels : props.problem || WORDS.noModels,
)

/* -------------------------------- Handlers -------------------------------- */
function onChoose(id: string): void {
  const model = props.models.find((one) => getModelId(one) === id)
  if (model) emit('choose', model)
}
</script>

<template>
  <ChoiceSheet
    v-model:open="isOpen"
    :title="WORDS.model"
    :sections="sections"
    :current-label="WORDS.current"
    :away-label="WORDS.absent"
    @choose="onChoose"
  >
    <template #empty>
      <p class="model-sheet__status" role="status">{{ status }}</p>
    </template>
  </ChoiceSheet>
</template>

<style scoped>
.model-sheet__status {
  margin: 0;
  padding: 0.875rem 0.75rem;
  overflow-wrap: anywhere;
  color: var(--numen-hushed);
}
</style>
