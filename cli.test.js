import test from 'node:test'
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'

function run(args, input, mock) {
  const preload = mock ? ['--import', 'data:text/javascript,' + encodeURIComponent('globalThis.fetch = ' + mock)] : []
  const result = spawnSync(process.execPath, [...preload, 'cli.js', ...args], { input, encoding: 'utf8' })
  assert.equal(result.status === 0 ? result.stderr : result.stdout, '')
  return { status: result.status, ...JSON.parse(result.stdout || result.stderr) }
}

test('discover all routes and inspect one offline', () => {
  const routes = run(['list']).operations
  assert.equal(routes.length, 33)
  assert.ok(routes.some(route => route.name === 'stats/account'))
  const schema = run(['schema', 'stats/account'])
  assert.equal(schema.parameters.accountId.required, true)
  assert.ok(schema.responseFields.includes('success'))
})

test('preview respects repeated filters, CSV bulk and input constraints', () => {
  const preview = (name, data) => run(['get', name, '--dry-run', '--params', '-'], JSON.stringify(data))
  assert.equal(preview('cosmetics/search', {name:['A & B','C']}).url,
    'https://fnapi.osirion.gg/v1/cosmetics/search?name=A+%26+B&name=C')
  assert.match(preview('links/lookup-bulk', {linkCodes:['a','b']}).url, /linkCodes=a%2Cb$/)
  for (const [name, data] of [['stats/account', {}], ['news', {lang:'xx'}], ['news',{bad:1}],
    ['discovery/surface',{surfaceType:'PLAYER_PAGE'}], ['links/lookup-bulk',{linkCodes:['?']}],
    ['tournaments/leaderboard',{leaderboardEventId:'a',leaderboardEventWindowId:'b',page:101}]]) {
    assert.equal(preview(name,data).status, 2)
  }
})

test('GET returns JSON and reports upstream failures on stderr', () => {
  const get = mock => run(['get','news','--params','{"lang":"it"}'], undefined, mock)
  assert.equal(get(url => Response.json({ url: String(url) })).url, 'https://fnapi.osirion.gg/v1/news?lang=it')
  const limited = get(() => new Response('', {status:429, headers:{'Retry-After':'10'}}))
  assert.equal(limited.status, 4)
  assert.equal(limited.error.retryAfter, '10')
  assert.equal(get(() => new Response('html')).status, 3)
  assert.equal(get(() => Response.json({success:false})).status, 3)
  assert.equal(get(() => { throw Error('offline') }).status, 5)
})

test('reduce a nested list to selected fields', () => {
  const mock = () => Response.json({data:{items:[{id:1, text:'large'}, {id:2}]}})
  const select = path => run(['get','news','--select',path,'--limit','1','--fields','id'], undefined, mock)
  assert.deepEqual(select('data.items').data, [{id:1}])
  assert.equal(select('data.missing').status, 2)
})

test('expose Osirion error details to the caller', () => {
  const result = run(['get','news'], undefined, () => Response.json({
    success: false, errorCode: 'NOT_FOUND', errorMessage: 'No data'
  }, {status: 404}))
  assert.equal(result.error.status, 404)
  assert.equal(result.error.apiCode, 'NOT_FOUND')
  assert.equal(result.error.message, 'No data')
})

test('news accepts linkCode only in creative mode', () => {
  const preview = params => run(['get', 'news', '--dry-run', '--params', JSON.stringify(params)])
  assert.equal(preview({linkCode:'abc', mode:'br'}).status, 2)
  assert.equal(preview({linkCode:'abc'}).status, 2)
  assert.equal(preview({linkCode:'abc', mode:'creative'}).status, 0)
})
