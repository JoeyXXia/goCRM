import assert from 'node:assert/strict'
import { test } from 'node:test'
import { buildSvgSymbols, localSvgSprite } from '../vitePlugin/localSvgSprite.js'

test('keeps localIcon IDs, viewBox and vector contents without fixed dimensions', () => {
  const symbols = buildSvgSymbols([{ id: 'lock', source: '<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path fill="currentColor" d="M0 0h24v24z"/></svg>' }])
  assert.match(symbols, /<symbol id="lock" viewBox="0 0 24 24">/)
  assert.match(symbols, /fill="currentColor"/)
  assert.doesNotMatch(symbols, /width=|height=|xmlns=/)
})
test('fails on duplicate IDs and malformed repository assets', () => {
  assert.throws(() => buildSvgSymbols([{ id: 'lock', source: '<svg></svg>' }, { id: 'lock', source: '<svg></svg>' }]), /duplicate/)
  assert.throws(() => buildSvgSymbols([{ id: 'bad', source: '<html />' }]), /Invalid local SVG/)
})
test('registers the actual repository icons in both dev and build HTML', () => {
  const html = localSvgSprite(['./src/plugin/', './src/assets/icons/']).transformIndexHtml('<html><body><div id="app"></div></body></html>')
  assert.match(html, /<body><svg id="gva-svg-sprite"/)
  assert.match(html, /id="lock"/)
  assert.match(html, /id="customer-gva"/)
  assert.match(html, /<div id="app"><\/div>/)
})
