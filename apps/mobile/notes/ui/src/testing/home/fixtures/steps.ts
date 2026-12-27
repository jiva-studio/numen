/**
 * The steps the stories of the home screen take on the phone, as a person takes them.
 */
import { expect, userEvent, waitFor, within } from 'storybook/test'

export const getButton = (canvas: HTMLElement, name: string | RegExp) =>
  within(canvas).getByRole('button', { name })

/** Switches to the view named so with the capsule, and waits until it takes touches. */
export const openView = async (canvas: HTMLElement, name: string) => {
  await userEvent.click(within(canvas).getByRole('button', { name }))
  await waitFor(() =>
    expect(within(canvas).getAllByRole('region', { name, hidden: true })[0]).not.toHaveAttribute(
      'inert',
    ),
  )
}

export const openNote = async (canvasElement: HTMLElement) => {
  const canvas = within(canvasElement)
  await openView(canvasElement, 'Notes')
  await userEvent.click(
    canvas.getAllByRole('button', { name: /^The Design of Everyday Things/ })[0],
  )
  await waitFor(() =>
    expect(
      within(getNoteText(canvasElement)).getByText('The Design of Everyday Things'),
    ).toBeVisible(),
  )
}

/** The text of the open note, which the plugin Notes draws in a shadow root. */
export const getNoteText = (canvasElement: HTMLElement): HTMLElement => {
  const pane = within(canvasElement).getByTestId('note-page').querySelector('[data-plugin-id]')
  const text = pane?.shadowRoot?.querySelector<HTMLElement>('.cm-content')
  if (!text) throw new Error('the note page draws no editor')
  return text
}

/** Writes `text` at the end of the open note, as a keyboard does; user-event types nothing in a shadow root. */
export const writeInNote = (canvasElement: HTMLElement, text: string): void => {
  const lines = getNoteText(canvasElement).querySelectorAll('.cm-line')
  lines.item(lines.length - 1).append(text)
}

/** Taps the notes named on the plex, one after another, lifts the finger off the last, and returns the plex. */
export const focusInPlex = async (canvasElement: HTMLElement, titles: readonly string[]) => {
  const plex = within(within(canvasElement).getByRole('region', { name: 'Plex' }))
  for (const title of titles) {
    await userEvent.click(await plex.findByLabelText(new RegExp(`^${title}, `, 'u')))
    await userEvent.unhover(await plex.findByLabelText(`${title}, focus`))
  }
  return plex
}

/** Sends a message to the agent from the bar and returns the card with its answer once the card has risen. */
export const sendMessage = async (canvasElement: HTMLElement) => {
  const canvas = within(canvasElement)
  await userEvent.click(getButton(canvasElement, 'Ask Numen'))
  await userEvent.type(
    canvas.getByRole('textbox', { name: 'Message to Numen' }),
    'Add review Anna’s badge mockups',
  )
  await userEvent.click(getButton(canvasElement, 'Send to Numen'))
  // Plex says in a status of its own how many notes it has no room for.
  const card = await waitFor(() => {
    const found = canvas
      .getAllByRole('status')
      .find((one) =>
        one.textContent.includes('Added “Review Anna’s badge mockups” to Launch checklist'),
      )
    if (!found) throw new Error('no answer yet')
    return found
  })
  await Promise.allSettled(card.getAnimations().map((rise) => rise.finished))
  return card
}
