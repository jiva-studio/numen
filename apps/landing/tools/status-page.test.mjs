/**
 * How the status page writes the uptime, the bars and the tooltips of a card, from invented values.
 */
import assert from 'node:assert/strict'
import test from 'node:test'
import { formatUptime, getBarState, getDayLabel, getSummary, isStatusFeed } from '../src/scripts/status.ts'

test('the uptime is floored to two decimals and reads 100% only at 100', () => {
  assert.equal(formatUptime(100), '100%')
  assert.equal(formatUptime(99.9999999), '99.99%')
  assert.equal(formatUptime(99.9999), '99.99%')
  assert.equal(formatUptime(99.996), '99.99%')
  assert.equal(formatUptime(99.99), '99.99%')
  assert.equal(formatUptime(93.1), '93.10%')
  assert.equal(formatUptime(0), '0.00%')
  assert.equal(formatUptime(null), 'no data')
})

test('a day below 99.9 percent is a bad bar, a day without data an empty one', () => {
  assert.equal(getBarState(100), 'up')
  assert.equal(getBarState(99.9), 'up')
  assert.equal(getBarState(99.899), 'bad')
  assert.equal(getBarState(0), 'bad')
  assert.equal(getBarState(null), 'none')
})

test('the last bar is the UTC day of the feed and the first is 89 days before', () => {
  const updated = '2026-03-10T00:30:00.000Z'
  assert.equal(getDayLabel(updated, 89, 90, 58.3), '10 Mar: 58.30%')
  assert.equal(getDayLabel(updated, 0, 90, null), '11 Dec: no data')
})

test('the footer shows the uptime and the response time when there is one', () => {
  const service = { group: 'Site', name: 'Forum', status: 'up', uptime90: 99.996, responseMs: 549, days: [] }
  assert.deepEqual(getSummary(service), { uptime: '99.99%', response: ' · 549 ms' })
  assert.deepEqual(getSummary({ ...service, responseMs: null }), { uptime: '99.99%', response: '' })
})

test('a feed the cards cannot read is rejected', () => {
  const service = { group: 'Site', name: 'Sync', status: 'down', uptime90: 93.1, responseMs: null, days: [null, 100, 58.3] }
  const feed = { updated: '2026-03-10T00:30:00.000Z', services: [service] }
  assert.equal(isStatusFeed(feed), true)
  assert.equal(isStatusFeed({ updated: feed.updated }), false)
  assert.equal(isStatusFeed({ ...feed, updated: 'yesterday' }), false)
  assert.equal(isStatusFeed({ ...feed, services: [{ ...service, status: 'degraded' }] }), false)
  assert.equal(isStatusFeed({ ...feed, services: [{ ...service, status: 'toString' }] }), false)
  assert.equal(isStatusFeed({ ...feed, services: [{ ...service, days: ['100'] }] }), false)
  assert.equal(isStatusFeed({ ...feed, services: [{ ...service, uptime90: '93.1' }] }), false)
  assert.equal(isStatusFeed(null), false)
})
