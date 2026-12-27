/** A reader over one chapter that takes the keys, keeps the offset in front and can enlarge the text. */
import type { TextRange } from '@numen/ui'
import { onBeforeUnmount, onMounted, ref } from 'vue'
import Book from '../ui/Book.vue'
import type { Chapter } from './book'

export const activeReading =
  (chapter: Chapter, highlights: readonly TextRange[] = []) =>
  () => ({
    components: { Book },
    setup() {
      const offset = ref(chapter.span.start)
      const size = ref(1)
      const target = ref<{ offset: number } | null>(null)
      const book = ref<{ handleKey(event: KeyboardEvent): boolean } | null>(null)
      const handleKeydown = (event: KeyboardEvent) => {
        if (book.value?.handleKey(event)) event.preventDefault()
      }
      onMounted(() => window.addEventListener('keydown', handleKeydown))
      onBeforeUnmount(() => window.removeEventListener('keydown', handleKeydown))

      return {
        offset,
        size,
        book,
        markup: chapter.markup,
        span: chapter.span,
        highlights,
        target,
        onMove: (to: number) => {
          offset.value = to
        },
        jump: (event: Event) => {
          if (event instanceof CustomEvent) target.value = { offset: Number(event.detail) }
        },
        larger: () => {
          size.value *= 1.25
        },
      }
    },
    template: `
      <div class="h-full" :data-front="offset" @jump="jump">
        <button type="button" aria-label="Larger" class="sr-only" @click="larger">Larger</button>
        <Book
          ref="book"
          class="h-full"
          :markup="markup"
          :span="span"
          :book="span"
          :at="offset"
          :text-size="size"
          :highlights="highlights"
          :target="target"
          @move="onMove"
        />
      </div>
    `,
  })
