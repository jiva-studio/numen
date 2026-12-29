<script setup lang="ts">
/**
 * A card above the bar that asks what the new note called `title` is to the note in focus, called `linkedTitle`: its
 * parent, its child or a jump, emitted as `choose`. Each choice says under its name what it makes. The first choice takes the focus once the card is drawn.
 */
import { computed, onMounted, useTemplateRef } from 'vue'
import { ArrowDown, ArrowLeft, ArrowUp } from '@lucide/vue'
import { ActionRow } from '@numen/mobile-ui'
import type { NoteRole } from '@/entities/note'
import { t } from '@/shared/lib/t'
import RoleDetail from './RoleDetail.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ title: string; linkedTitle: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ choose: [role: NoteRole] }>()

/** Stand where the titles go in a translated sentence, so that it can be cut there. */
const TITLE_MARK = '\uE000'
const NOTE_MARK = '\uE001'

/* --------------------------------- State ---------------------------------- */
const roles = computed(
  () =>
    [
      {
        role: 'parent',
        icon: ArrowUp,
        label: t('noteCreate.asParent'),
        pieces: getPieces('noteCreate.asParentOf'),
      },
      {
        role: 'child',
        icon: ArrowDown,
        label: t('noteCreate.asChild'),
        pieces: getPieces('noteCreate.asChildOf'),
      },
      {
        role: 'jump',
        icon: ArrowLeft,
        label: t('noteCreate.asJump'),
        pieces: getPieces('noteCreate.asJumpFrom'),
      },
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

/* -------------------------------- Helpers --------------------------------- */
/** The sentence `key` in pieces, the two titles apart from the words around them. */
function getPieces(
  key: 'noteCreate.asParentOf' | 'noteCreate.asChildOf' | 'noteCreate.asJumpFrom',
) {
  return t(key, { title: TITLE_MARK, note: NOTE_MARK })
    .split(/([\uE000\uE001])/)
    .filter((text) => text !== '')
    .map((text) => {
      if (text === TITLE_MARK) return { text: props.title, isTitle: true }
      if (text === NOTE_MARK) return { text: props.linkedTitle, isTitle: true }
      return { text, isTitle: false }
    })
}
</script>

<template>
  <section
    ref="card"
    class="note-role-choice card-numen"
    :aria-label="t('noteCreate.newNote', { title })"
  >
    <ActionRow
      v-for="one in roles"
      :key="one.role"
      :title="one.label"
      :icon="one.icon"
      :data-testid="`create-${one.role}`"
      @click="onChoose(one.role)"
    >
      <template #detail>
        <RoleDetail :pieces="one.pieces" />
      </template>
    </ActionRow>
  </section>
</template>

<style scoped>
.note-role-choice {
  display: flex;
  flex-direction: column;
  gap: var(--numen-sheet-inset);
  box-sizing: border-box;
  padding: var(--numen-sheet-inset);
}
</style>
