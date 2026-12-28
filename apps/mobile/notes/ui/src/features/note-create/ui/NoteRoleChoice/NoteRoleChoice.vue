<script setup lang="ts">
/**
 * A card above the bar that asks what the new note called `title` is to the note in focus: its parent, its child or
 * a jump, emitted as `choose`. The first choice takes the focus once the card is drawn.
 */
import { computed, onMounted, useTemplateRef } from 'vue'
import { ArrowDown, ArrowLeft, ArrowUp } from '@lucide/vue'
import { ListRow } from '@numen/mobile-ui'
import type { NoteRole } from '@/entities/note'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ title: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ choose: [role: NoteRole] }>()

/* --------------------------------- State ---------------------------------- */
const roles = computed(
  () =>
    [
      { role: 'parent', icon: ArrowUp, label: t('noteCreate.asParent') },
      { role: 'child', icon: ArrowDown, label: t('noteCreate.asChild') },
      { role: 'jump', icon: ArrowLeft, label: t('noteCreate.asJump') },
    ] as const,
)

const card = useTemplateRef<HTMLElement>('card')

/* --------------------------------- Hooks ---------------------------------- */
onMounted(() => {
  card.value?.querySelector('button')?.focus()
})

/* -------------------------------- Handlers -------------------------------- */
function onChoose(role: NoteRole): void {
  emit('choose', role)
}
</script>

<template>
  <section
    ref="card"
    class="note-role-choice card-numen"
    :aria-label="t('noteCreate.newNote', { title })"
  >
    <ListRow
      v-for="one in roles"
      :key="one.role"
      :title="one.label"
      :icon="one.icon"
      :data-testid="`create-${one.role}`"
      @open="onChoose(one.role)"
    />
  </section>
</template>

<style scoped>
.note-role-choice {
  box-sizing: border-box;
  padding: var(--numen-sheet-inset);
}
</style>
