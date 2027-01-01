import { createServer } from 'node:http'
import assert from 'node:assert/strict'
import { chromium, webkit } from 'playwright'
import serve from 'sirv'

const server = createServer(serve('apps/mobile/notes/ui/storybook-static', { dev: true }))
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
const base = 'http://127.0.0.1:' + server.address().port
const story = '/iframe.html?id=screens-phone-chats-answer--the-next-answer&viewMode=story'

async function check(engine) {
  const browser = await engine.launch()
  try {
    const page = await browser.newPage({ viewport: {width: 390, height: 844} })
    page.setDefaultTimeout(12000)
    await page.goto(base + story)
    const card = page.locator('.answer-card')
    const handle = card.locator('.answer-card__handle')
    await card.getByText('What is still open before the beta?').waitFor()
    await card.getByText('Launch checklist', {exact: true}).first().waitFor()
    const sample = () => card.evaluate(element => {
      const box = element.getBoundingClientRect()
      return {height: box.height, bottom: box.bottom, opacity: Number(getComputedStyle(element).opacity)}
    })
    await page.waitForTimeout(400)
    const initial = await sample()
    console.log(engine.name(), 'initial', initial)
    const mouse = page.mouse
    const press = async () => {
      const box = await handle.boundingBox()
      const x = box.x + box.width / 2
      const y = box.y + box.height / 2
      await mouse.move(x,y)
      await mouse.down()
      return async delta => {
        await mouse.move(x,y + delta, {steps: 5})
        await page.waitForTimeout(50)
        const state = await sample()
        console.log(engine.name(),delta,state)
        assert.ok(Math.abs(state.bottom - initial.bottom) < 1.5, 'The foot moved')
        return state
      }
    }
    const move = await press()
    const raised = await move(-120)
    assert.ok(raised.height > initial.height + 90)
    assert.equal(raised.opacity, 1)
    await mouse.up()
    await page.waitForTimeout(300)
    const lower = await press()
    const partial = await lower(60)
    assert.ok(partial.height > initial.height && partial.height < raised.height)
    assert.equal(partial.opacity, 1)
    const past = await lower(raised.height - initial.height + 30)
    assert.ok(past.height < initial.height && past.height > initial.height - 30)
    assert.equal(past.opacity, 1)
    await mouse.up()
    await page.waitForTimeout(300)
    const restored = await sample()
    assert.ok(Math.abs(restored.height - initial.height) < 2)
    const close = await press()
    await card.evaluate(element => {
      const frames = []
      window.closingFrames = frames
      function record() {
        if (!element.isConnected) return
        const box = element.getBoundingClientRect()
        const style = getComputedStyle(element)
        frames.push({bottom:box.bottom, clip:style.clipPath, opacity:Number(style.opacity)})
        requestAnimationFrame(record)
      }
      record()
    })
    await close(52)
    await card.waitFor({state: 'detached'})
    const frames = await page.evaluate(() => window.closingFrames)
    console.log(engine.name(), 'closing', JSON.stringify(frames))
    assert.ok(frames.length >= 3)
    assert.ok(frames.every(frame => Math.abs(frame.bottom - initial.bottom) < 1.5))
    assert.ok(frames.some(frame => frame.opacity === 1 && frame.clip.includes('%') && !frame.clip.startsWith('inset(100%')))
    assert.ok(frames.some(frame => frame.opacity > 0 && frame.opacity < 1))
    await mouse.up()
    console.log(engine.name(), 'dismissed')
    await page.goto(base + story.replace('the-next-answer','a-long-answer-card-with-undo'))
    await card.getByRole('button',{ name: 'Undo' }).waitFor()
    await card.getByRole('button',{ name: 'OK' }).waitFor()
    await page.waitForTimeout(500)
    const withButtons = await sample()
    const dismissWithButtons = await press()
    await dismissWithButtons(60)
    await card.waitFor({state:'detached'})
    await mouse.up()
    console.log(engine.name(), 'dismissed with actions', withButtons)
  } finally {
    await browser.close()
  }
}

try {
  await check(chromium)
  await check(webkit)
} finally {
  server.close()
}
