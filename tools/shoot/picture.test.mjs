import assert from 'node:assert/strict'
import { test } from 'node:test'
import { isSameDrawing } from './picture.mjs'

const WIDTH = 80
const HEIGHT = 40
const PAPER = 240

const drawPicture = (getLevel, info = {}) => {
  const { width, height, channels } = { width: WIDTH, height: HEIGHT, channels: 3, ...info }
  const data = Buffer.alloc(width * height * channels)
  for (let y = 0; y < height; y += 1) {
    for (let x = 0; x < width; x += 1) {
      data.fill(getLevel(x, y), (y * width + x) * channels, (y * width + x + 1) * channels)
    }
  }
  return { data, info: { width, height, channels } }
}

const isIcon = (x, y) => x >= 20 && x < 34 && y >= 12 && y < 26 && (x + y) % 7 < 2
const drawIcon = (x, y) => (isIcon(x, y) ? 60 : PAPER)

test('a picture is the same as itself', () => {
  assert.ok(isSameDrawing(drawPicture(drawIcon), drawPicture(drawIcon)))
})

test('another smoothing of the edges is the same picture', () => {
  const smoothed = drawPicture((x, y) =>
    isIcon(x, y) && (x * 3 + y) % 11 === 0 ? 97 : drawIcon(x, y),
  )
  assert.ok(isSameDrawing(drawPicture(drawIcon), smoothed))
})

test('a missing icon is another picture', () => {
  assert.ok(!isSameDrawing(drawPicture(drawIcon), drawPicture(() => PAPER)))
})

test('a line turned the other way is another picture', () => {
  const rising = drawPicture((x, y) => (x < 16 && x === 15 - y ? 60 : PAPER))
  const falling = drawPicture((x, y) => (x < 16 && x === y ? 60 : PAPER))
  assert.ok(!isSameDrawing(rising, falling))
})

test('a background of a slightly different color is another picture', () => {
  const tinted = drawPicture((x, y) => (y < 16 ? drawIcon(x, y) - 6 : drawIcon(x, y)))
  assert.ok(!isSameDrawing(drawPicture(drawIcon), tinted))
})

test('a picture of another size is another picture', () => {
  assert.ok(!isSameDrawing(drawPicture(() => PAPER), drawPicture(() => PAPER, { width: 88 })))
})
