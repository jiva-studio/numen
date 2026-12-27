/**
 * Navigation state and controls for a document.
 */
import { ref, type ShallowRef } from 'vue'
import type { Page } from '../types'

export function useDocumentNavigation(pages: ShallowRef<readonly Page[]>) {
  const pageNumber = ref(0)

  const goToPage = async (page: number) => {
    if (pages.value.length === 0) return
    pageNumber.value = Math.trunc(page)
  }

  const goToNextPage = () => goToPage(pageNumber.value + 1)
  const goToPreviousPage = () => goToPage(pageNumber.value - 1)

  return {
    pageNumber,
    goToPage,
    goToNextPage,
    goToPreviousPage,
  }
}
