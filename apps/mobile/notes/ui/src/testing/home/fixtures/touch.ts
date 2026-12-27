/**
 * A finger on the plex of the phone screen. The events carry the pointer type of a touch, which starts the gestures
 * of a finger and not those of a mouse, and end without the click a browser sends after a tap. The browser captures a
 * touch to the element it starts on, and refuses `setPointerCapture` for a dispatched event, so the capture is
 * reproduced here.
 */
import { expect, fireEvent, waitFor, within } from 'storybook/test'
import { getPointerPosition } from '@numen/ui/testing'

interface Position {
  readonly clientX: number
  readonly clientY: number
}

const createTouch = (at: Position) => ({ ...at, pointerId: 1, pointerType: 'touch', button: 0 })

/** The plex takes a finger for touch only on a device that reports touch points. Returns the restore. */
export const reportTouchPoints = () => {
  Object.defineProperty(navigator, 'maxTouchPoints', { configurable: true, value: 5 })
  return () => Reflect.deleteProperty(navigator, 'maxTouchPoints')
}

/** The place `across` and `down` of the screen, as fractions of its size. */
export const getScreenPosition = (canvasElement: HTMLElement, across: number, down: number) =>
  getPointerPosition(within(canvasElement).getByTestId('phone'), across, down)

const putFingerDown = async (note: Element) => {
  // Vue leaves out an event sent in the millisecond the note was drawn.
  await new Promise((resolve) => requestAnimationFrame(resolve))
  const touch = createTouch(getPointerPosition(note))
  await fireEvent.pointerDown(note, touch)
  await fireEvent.gotPointerCapture(note, touch)
}

const moveAndLift = async (target: Element, to: Position) => {
  await fireEvent.pointerMove(target, createTouch(to))
  await fireEvent.pointerUp(target, createTouch(to))
}

/** Moves a finger from the middle of the note to `to` and lifts it there, without resting first. */
export const swipeFromNote = async (note: Element, to: Position) => {
  await putFingerDown(note)
  await moveAndLift(note, to)
}

/** Rests a finger on the note until a line is drawn from it, then drags the line to `to` and lifts the finger there. */
export const dragLineFromNote = async (note: Element, to: Position) => {
  const drawing = note.closest('svg')
  if (!drawing) throw new Error('the note is not drawn on the plex')
  let holder = note
  drawing.setPointerCapture = () => {
    holder = drawing
  }
  await putFingerDown(note)
  await waitFor(() => expect(drawing.querySelector('.plex__thread')).not.toBeNull())
  if (holder !== note) {
    const touch = createTouch(getPointerPosition(note))
    await fireEvent.lostPointerCapture(note, touch)
    await fireEvent.gotPointerCapture(holder, touch)
  }
  await moveAndLift(holder, to)
}
