/**
 * How the status page writes the uptime, the bars and the tooltips of a card, from invented values.
 */
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  formatDuration,
  formatUptime,
  getBarState,
  getDayLabel,
  getHeadline,
  getIncidentText,
  getSummary,
  getUpdatedLine,
  isStatusFeed,
} from '../src/scripts/status.ts'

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

test('the heading says all systems are operational, or names the services that are down', () => {
  const service = (name, status) => ({ group: 'Site', name, status, uptime90: 100, responseMs: 80, days: [] })
  const feed = (...services) => ({ updated: '2026-03-10T09:05:00.000Z', services })
  assert.deepEqual(getHeadline(feed(service('Website', 'up'), service('Sync', 'paused'))), {
    tone: 'up',
    text: 'All systems',
    accent: 'operational.',
  })
  assert.deepEqual(getHeadline(feed(service('Website', 'up'), service('Forum', 'down'))), {
    tone: 'down',
    text: 'Forum is',
    accent: 'down.',
  })
  assert.deepEqual(getHeadline(feed(service('Docs', 'down'), service('Forum', 'down'), service('Sync', 'down'))), {
    tone: 'down',
    text: 'Docs, Forum and Sync are',
    accent: 'down.',
  })
  assert.deepEqual(getHeadline(null), { tone: 'unknown', text: 'Status', accent: 'unavailable.' })
})

test('the line under the heading gives the time of the feed, or asks to try again', () => {
  const feed = { updated: '2026-03-10T09:05:00.000Z', services: [] }
  assert.match(getUpdatedLine(feed, 'en-GB'), /^Updated at \d{2}:\d{2}$/)
  assert.equal(getUpdatedLine(null), 'Try again in a minute.')
})

test('a duration reads in minutes, hours and days', () => {
  assert.equal(formatDuration(20), '1 min')
  assert.equal(formatDuration(305), '5 min')
  assert.equal(formatDuration(3600), '1 h')
  assert.equal(formatDuration(4800), '1 h 20 min')
  assert.equal(formatDuration(90_000), '1 d 1 h')
  assert.equal(formatDuration(null), '')
})

test('an incident says how long the service was down and why, or that it is down now', () => {
  const incident = { name: 'Sync', started: '2026-12-02T09:51:19.000Z', durationSec: 304, reason: '503 Service Unavailable', ongoing: false }
  assert.equal(getIncidentText(incident), 'Down for 5 min · 503 Service Unavailable')
  assert.equal(getIncidentText({ ...incident, reason: null }), 'Down for 5 min')
  assert.equal(getIncidentText({ ...incident, ongoing: true, durationSec: 600 }), 'Down now, for 10 min · 503 Service Unavailable')
})

test('a feed with incidents of another shape is rejected, a feed without incidents is read', () => {
  const service = { group: 'Site', name: 'Sync', status: 'up', uptime90: 100, responseMs: 80, days: [] }
  const feed = { updated: '2026-12-05T16:00:00.000Z', services: [service] }
  const incident = { name: 'Sync', started: '2026-12-02T09:51:19.000Z', durationSec: 304, reason: null, ongoing: false }
  assert.equal(isStatusFeed(feed), true)
  assert.equal(isStatusFeed({ ...feed, incidents: [incident] }), true)
  assert.equal(isStatusFeed({ ...feed, incidents: [{ ...incident, ongoing: 'no' }] }), false)
  assert.equal(isStatusFeed({ ...feed, incidents: 'none' }), false)
})
