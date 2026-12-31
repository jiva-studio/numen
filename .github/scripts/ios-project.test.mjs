// The iOS project of Numen Notes: the devices it is for and what it declares to the App Store.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { describe, it } from 'node:test'

const APP = new URL('../../apps/mobile/notes/ios/App/', import.meta.url)
const project = readFileSync(new URL('App.xcodeproj/project.pbxproj', APP), 'utf8')
const info = readFileSync(new URL('App/Info.plist', APP), 'utf8')
const { images } = JSON.parse(
  readFileSync(new URL('App/Assets.xcassets/AppIcon.appiconset/Contents.json', APP), 'utf8'),
)

describe('the iOS project', () => {
  it('is for the iPhone in every configuration', () => {
    const projectConfigurations = project.match(/SDKROOT = iphoneos;/g).length
    const families = [...project.matchAll(/TARGETED_DEVICE_FAMILY = (.+?);/g)].map(
      ([, family]) => family,
    )
    assert.deepEqual(families, Array(projectConfigurations).fill('1'))
  })

  it('declares its own encryption', () => {
    assert.match(info, /<key>ITSAppUsesNonExemptEncryption<\/key>\s*<false\/>/)
  })

  it('has no key and no icon of the iPad', () => {
    assert.doesNotMatch(info, /~ipad/)
    assert.deepEqual(
      images.filter(({ idiom }) => idiom === 'ipad'),
      [],
    )
  })
})
