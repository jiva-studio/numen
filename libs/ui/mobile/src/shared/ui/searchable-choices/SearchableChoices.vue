<script setup lang="ts">
/**
 * A long list of choices with a field above it that narrows the list the way every searched list of @numen/ui does
 * (`filterItems`: each typed word in the text, in any case).
 * The current item is marked; a tap chooses an item. The `lead` slot draws something before an item's text.
 */
import { computed, ref } from 'vue'
import { filterItems, type ListItem } from '@numen/ui'
import { ChoiceRow } from '../choice-row'
import { SettingsGroup } from '../settings-group'
import { TextField } from '../text-field'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  label: string
  items: readonly ListItem[]
}>()

const current = defineModel<string>({ default: '' })

defineSlots<{ lead?: (props: { id: string }) => unknown }>()

/* --------------------------------- State ---------------------------------- */
const words = ref('')
const found = computed(() => filterItems(props.items, words.value))
</script>

<template>
  <TextField
    v-model="words"
    class="numen searchable-choices__find"
    :label="label"
    :placeholder="label"
    is-search
  />
  <SettingsGroup>
    <ChoiceRow
      v-for="item in found"
      :key="item.id"
      :title="item.text"
      :is-current="item.id === current"
      :is-disabled="item.isDisabled === true"
      @choose="current = item.id"
    >
      <template v-if="$slots.lead" #lead>
        <slot name="lead" :id="item.id" />
      </template>
    </ChoiceRow>
  </SettingsGroup>
</template>

<style scoped>
/* The field is alone on the page, so it rounds like a card. */
.searchable-choices__find {
  margin-block-end: 1rem;
  border-radius: var(--numen-radius-sheet);
}
</style>
