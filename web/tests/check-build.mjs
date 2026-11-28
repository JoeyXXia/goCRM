import assert from 'node:assert/strict'
import { readFileSync, existsSync } from 'node:fs'
import { resolve } from 'node:path'
const html = readFileSync('dist/index.html', 'utf8')
assert.ok(html.length > 1000, 'Built homepage is empty or incomplete')
assert.match(html, /id="app"/, 'Missing app mount')
assert.match(html, /id="gva-svg-sprite"/, 'Missing local SVG sprite')
assert.match(html, /<symbol id="lock"/, 'Missing local lock icon')
const entry = html.match(/<script[^>]*type="module"[^>]*src="([^"]+)"/)
assert.ok(entry, 'Missing production module entry')
assert.ok(existsSync(resolve('dist', entry[1].replace(/^\//, ''))), 'Missing production entry file')
console.log('Passed built HTML, app mount, local icons and production entry checks')
