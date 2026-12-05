<script setup lang="ts">
/* --------------------------------- Props ---------------------------------- */
import { computed } from 'vue'
import { indexLinkPieces, type LinkPiece, type LinkPieces } from '@/shared/lib/text/marks'
import { render } from './render'

const props = withDefaults(
  defineProps<{
    text: string
    isArriving?: boolean
    unresolved?: readonly string[]
    links?: readonly LinkPiece[]
    /**
     * The root the files the text names are served under, ending in a slash. Given, an HTML
     * picture of the text is drawn as its image; without it, it is text like any other HTML.
     */
    fileRoot?: string | undefined
  }>(),
  { isArriving: false, unresolved: () => [], links: () => [], fileRoot: undefined },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  /**
   * A link in the prose was pressed, with what it points at and the press
   * itself. Nothing here follows it: what a link means is the caller's, and so
   * is whether the browser should go there.
   */
  (event: 'follow', href: string, press: MouseEvent): void
}>()

/* --------------------------------- State ---------------------------------- */
/** The same set for as long as the unresolved addresses have the same members. */
const deadAddresses = computed<ReadonlySet<string>>((previous) => {
  const members = new Set(props.unresolved)
  return previous && isSameSet(previous, members) ? previous : members
})
/** The same index for as long as the links are the same. */
const linkPieces = computed<LinkPieces>((previous) =>
  previous && isSameLinks(previous, props.links) ? previous : indexLinkPieces(props.links),
)
const callerHrefs = computed(() => new Set(props.links.map((one) => one.href)))
const renderedContent = computed(() =>
  render(props.text, deadAddresses.value, linkPieces.value, props.fileRoot),
)
const Drawn = () => renderedContent.value

/* -------------------------------- Handlers -------------------------------- */
const onClick = (press: MouseEvent) => {
  const target = press.target as Partial<Pick<Element, 'closest'>> | null
  const link = target?.closest?.('a')
  const href = link?.getAttribute('href')
  if (!href) return
  if (callerHrefs.value.has(href)) press.preventDefault()
  emit('follow', href, press)
}

/* -------------------------------- Helpers --------------------------------- */
function isSameLinks(index: LinkPieces, links: readonly LinkPiece[]) {
  const indexed = [...index.values()].flat()
  return (
    indexed.length === links.length &&
    links.every((one) =>
      index
        .get(one.raw.charCodeAt(0))
        ?.some(
          (other) => other.raw === one.raw && other.href === one.href && other.text === one.text,
        ),
    )
  )
}

function isSameSet(a: ReadonlySet<string>, b: ReadonlySet<string>) {
  return a.size === b.size && [...a].every((one) => b.has(one))
}
</script>

<template>
  <div
    class="prose prose-sm prose-numen numen max-w-none break-words"
    :class="{ 'prose--arriving': isArriving }"
    @click="onClick"
  >
    <Drawn />
  </div>
</template>

<style scoped>
.prose {
  user-select: text;
  -webkit-user-select: text;
}
</style>
