import test from 'node:test'
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

test('npm archive installs offline and exposes osirion outside the project', t => {
  const dir = mkdtempSync(join(tmpdir(), 'osirion package-'))
  t.after(() => rmSync(dir, { recursive: true, force: true }))
  const options = { encoding: 'utf8', timeout: 30000 }
  const archive = execFileSync('npm', [
    'pack', '--silent', '--offline', '--ignore-scripts', '--pack-destination', dir
  ], options).trim()
  execFileSync('npm', [
    'install', '--offline', '--ignore-scripts', '--no-audit', '--no-fund', '--prefix', dir, join(dir, archive)
  ], { ...options, cwd: dir })
  const bin = join(dir, 'node_modules', '.bin', 'osirion')
  const output = execFileSync(bin, ['get', 'news', '--params', '-', '--dry-run'], {
    ...options, cwd: dir, input: '{"lang":"it"}'
  })
  assert.deepEqual(JSON.parse(output), { method: 'GET', url: 'https://fnapi.osirion.gg/v1/news?lang=it' })
})
