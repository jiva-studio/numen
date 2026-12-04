/**
 * Wires the hero promo video lightbox: clicking the hero screenshot opens the modal dialog and
 * loads/plays the video lazily; closing via the button, Escape, or backdrop click pauses playback
 * and returns focus to the trigger.
 */
export function initPromoLightbox(): void {
  const dialog = document.querySelector<HTMLDialogElement>('[data-promo-lightbox]')
  const triggers = document.querySelectorAll<HTMLButtonElement>('[data-promo-open]')
  const video = dialog?.querySelector<HTMLVideoElement>('[data-promo-video]')
  if (!dialog || triggers.length === 0 || !video) return

  let lastTrigger: HTMLButtonElement | null = null

  for (const trigger of triggers) {
    trigger.addEventListener('click', () => {
      lastTrigger = trigger
      const src = video.dataset['src']
      if (src && video.getAttribute('src') !== src) {
        video.src = src
      }
      dialog.showModal()
      dialog.querySelector<HTMLElement>('[data-promo-close]')?.focus()
      video.play().catch(() => undefined)
    })
  }

  dialog.querySelector('[data-promo-close]')?.addEventListener('click', () => dialog.close())

  dialog.addEventListener('click', (event) => {
    const target = event.target
    if (!(target instanceof HTMLElement)) return
    if (target === dialog || target.matches('[data-promo-outside]')) {
      dialog.close()
    }
  })

  dialog.addEventListener('close', () => {
    video.pause()
    lastTrigger?.focus()
  })
}
