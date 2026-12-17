<script setup lang="ts">
/**
 * A card above the bar that asks what the new note called `title` is to the note in focus: its parent, its child or
 * a jump, emitted as `choose`. The first choice takes the focus once the card is drawn.
 */
import { onMounted, useTemplateRef } from 'vue'
import { ArrowDown, ArrowLeft, ArrowUp } from '@lucide/vue'
import { ListRow } from '@numen/mobile-ui'
import type { NoteRole } from '@/entities/note'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ title: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ choose: [role: NoteRole] }>()

/* --------------------------------- State ---------------------------------- */
const ROLES = [
  { role: 'parent', icon: ArrowUp, label: WORDS.asParent },
  { role: 'child', icon: ArrowDown, label: WORDS.asChild },
  { role: 'jump', icon: ArrowLeft, label: WORDS.asJump },
] as const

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
    :aria-label="`${WORDS.newNote} “${title}”`"
  >
    <ListRow
      v-for="one in ROLES"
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
