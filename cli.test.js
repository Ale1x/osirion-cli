import test from 'node:test'
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'

function run(args, input, mock) {
  const transport = mock ?? (() => { throw Error('Unexpected HTTP request') })
  const preload = 'data:text/javascript,' + encodeURIComponent('globalThis.fetch = ' + transport)
  const result = spawnSync(process.execPath, ['--import', preload, 'cli.js', ...args], {
    input, encoding: 'utf8', timeout: 5000
  })
  assert.ifError(result.error)
  assert.equal(result.status === 0 ? result.stderr : result.stdout, '')
  const body = JSON.parse(result.stdout || result.stderr)
  if (result.status !== 0) {
    assert.equal(body.error.code, result.status)
    assert.ok(body.error.message)
  }
  return { ...body, status: result.status }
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
  assert.equal(get(url => Response.json({ success: true, url: String(url) })).url, 'https://fnapi.osirion.gg/v1/news?lang=it')
  const limited = get(() => new Response('', {status:429, headers:{'Retry-After':'10'}}))
  assert.equal(limited.status, 4)
  assert.equal(limited.error.retryAfter, '10')
  assert.equal(get(() => new Response('html')).status, 3)
  assert.equal(get(() => Response.json({success:false})).status, 3)
  assert.equal(get(() => { throw Error('offline') }).status, 5)
})

test('reduce a nested list to selected fields', () => {
  const mock = () => Response.json({success:true, data:{items:[{id:1, text:'large'}, {id:2}]}})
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

test('reject unrelated JSON and malformed success envelopes even on HTTP 200', () => {
  for (const body of [null, [], {}, 'ok', { success: 'false' }, { success: 1 }]) {
    const result = run(['get', 'news'], undefined, '() => Response.json(' + JSON.stringify(body) + ')')
    assert.equal(result.status, 3, JSON.stringify(body))
    assert.equal(result.error.code, 3)
  }
})

// Independent examples from the public v0.5.30 contract.
const routes = {
  'ranked/account-ranks': ['modes', { accountId: 'epic' }],
  'ranked/modes': ['modes'],
  'accounts/lookup-by-account-id-bulk': ['accounts', { accountIds: ['epic'] }],
  'accounts/lookup-by-display-name': ['accounts', { displayName: 'Ninja' }],
  'affiliates/by-slug': ['affiliate', { slug: 'ninja' }],
  aes: ['version'],
  news: ['news'],
  cosmetics: ['cosmetics'],
  'cosmetics/upcoming': ['cosmetics'],
  'cosmetics/search': ['cosmetics'],
  'cosmetics/sets': ['sets'],
  'cosmetics/banners': ['banners'],
  weapons: ['weapons'],
  augments: ['augments'],
  maps: ['maps'],
  quests: ['questBundles'],
  'maps/mode': ['map', { id: 'br' }],
  'links/lookup': ['link', { linkCode: 'playlist_defaultsolo' }],
  'links/lookup-bulk': ['links', { linkCodes: ['solo', 'duo'] }],
  'discovery/surface': ['discovery'],
  'discovery/surface-page': ['discoveryPage', { pageToken: 'a+/b=&?#' }],
  playlists: ['playlists'],
  'season-passes': ['seasonPasses'],
  'season-passes/battle-pass': ['seasonPass'],
  'season-passes/og-pass': ['seasonPass'],
  'season-passes/festival-pass': ['seasonPass'],
  'season-passes/lego-pass': ['seasonPass'],
  'shop/item-shop': ['offers'],
  'shop/real-money-bundles': ['offers'],
  'shop/crew': ['prices'],
  tournaments: ['tournaments'],
  'tournaments/leaderboard': ['leaderboard', {
    leaderboardEventId: 'epicgames_Bog_Official', leaderboardEventWindowId: 'BOG_DAY1'
  }],
  'stats/account': ['groupedStats', { accountId: 'epic' }]
}

function preview(name, params) {
  return run(['get', name, '--dry-run', '--params', JSON.stringify(params)])
}

for (const [name, [field, params = {}]] of Object.entries(routes)) {
  test(name + ' schema, URL and required parameters', () => {
    const schema = run(['schema', name])
    assert.equal(schema.name, name)
    assert.ok(schema.responseFields.includes(field))
    const required = Object.keys(schema.parameters).filter(key => schema.parameters[key].required)
    assert.deepEqual(required.sort(), Object.keys(params).sort())
    const request = preview(name, params)
    assert.equal(request.method, 'GET')
    const url = new URL(request.url)
    assert.equal(url.origin + url.pathname, 'https://fnapi.osirion.gg/v1/' + name)
    assert.equal(url.hash, '')
    assert.equal(url.searchParams.size, required.length)
    for (const key of required) {
      assert.equal(url.searchParams.get(key), String(params[key]))
      const missing = { ...params }
      delete missing[key]
      assert.equal(preview(name, missing).status, 2)
    }
    assert.equal(preview(name, { ...params, unknown: true }).status, 2)
  })
}

test('invalid commands, malformed stdin and prototype keys fail offline', () => {
  for (const args of [
    ['get'], ['schema', 'constructor'], ['get', '../news'], ['get', 'https://example.org'],
    ['list', 'extra'], ['list', '--dry-run'], ['get', 'news', '--unknown'],
    ['get', 'news', '--params'], ['get', 'news', '--select', 'items..id'],
    ['get', 'news', '--fields', 'id,']
  ]) assert.equal(run(args).status, 2, args.join(' '))
  for (const input of ['', '{', '[]', 'null', 'true', '1', '"it"', '{"__proto__":{}}']) {
    assert.equal(run(['get', 'news', '--params', '-'], input).status, 2, input)
  }
  for (const limit of ['-1', '1.5', 'Infinity', '9007199254740992', '']) {
    assert.equal(run(['get', 'news', '--limit=' + limit]).status, 2, limit)
  }
  assert.deepEqual(run([]), run(['--help']))
  assert.ok(run(['-h']).usage.length)
})

test('bulk limits and exact CSV encoding for accounts and links', () => {
  for (const [name, key, max] of [
    ['accounts/lookup-by-account-id-bulk', 'accountIds', 100],
    ['links/lookup-bulk', 'linkCodes', 25]
  ]) {
    const ids = Array.from({ length: max }, (_, i) => String(i).padStart(32, '0'))
    assert.ok(preview(name, { [key]: ids }).url.endsWith(key + '=' + ids.join('%2C')))
    for (const value of [[], ids[0], [...ids, ids[0]], [null]]) {
      assert.equal(preview(name, { [key]: value }).status, 2)
    }
  }
})

test('integer bounds, string lengths, patterns, conditional IDs and booleans', () => {
  const name = 'tournaments/leaderboard'
  for (const page of [0, 100, -1, 101, 0.1, '1', null]) {
    const result = preview(name, { ...routes[name][1], page })
    assert.equal(result.status, page === 0 || page === 100 ? 0 : 2)
  }
  const lookup = 'accounts/lookup-by-display-name'
  const displayName = '🌍'.repeat(32)
  assert.equal(new URL(preview(lookup, { displayName }).url).searchParams.get('displayName'), displayName)
  assert.equal(preview(lookup, { displayName: displayName + 'a' }).status, 2)
  assert.equal(preview('discovery/surface', { surfaceType: 'PLAYER_PAGE', playerPageId: 'epic' }).status, 0)
  assert.match(preview('cosmetics/search', { hasVariants: false }).url, /hasVariants=false$/)
  for (const [route, params] of [
    ['cosmetics/search', { name: [] }], ['cosmetics/search', { name: ['ok', ''] }],
    ['cosmetics/search', { hasVariants: 'false' }], ['affiliates/by-slug', { slug: 'foo..bar' }],
    ['stats/account', { accountId: 'a'.repeat(31) }], ['maps/mode', { id: '../br' }]
  ]) assert.equal(preview(route, params).status, 2)
})

test('redirects, empty responses, server errors and rate limiting', () => {
  const request = mock => run(['get', 'news'], undefined, mock)
  const redirect = request((url, options) => {
    if (options.redirect !== 'manual') throw Error('Redirects enabled')
    return Response.redirect('https://example.org')
  })
  assert.equal(redirect.error.status, 302)
  assert.equal(request(() => new Response(null, { status: 204 })).status, 3)
  assert.equal(request(() => new Response('{"success":tr')).status, 3)
  const upstream = request(() => Response.json({
    success: false, errorCode: 'INTERNAL_QUERY_ERROR', errorMessage: 'Failed fetching discovery surface page data'
  }, { status: 500 }))
  assert.equal(upstream.status, 3)
  assert.equal(upstream.error.apiCode, 'INTERNAL_QUERY_ERROR')
  const limited = request(() => new Response('busy', { status: 429 }))
  assert.equal(limited.status, 4)
  assert.equal(limited.error.retryAfter, null)
})

test('timeout is classified as transport failure', () => {
  const result = run(['get', 'news'], undefined, (url, options) => {
    if (!(options.signal instanceof AbortSignal)) return Response.json({ success: true })
    throw new DOMException('Deadline exceeded', 'TimeoutError')
  })
  assert.equal(result.status, 5)
  assert.equal(result.error.message, 'Deadline exceeded')
})

test('projection preserves nulls and falsy fields, respects zero limit and rejects missing fields', () => {
  const mock = () => Response.json({
    success: true, modes: [{ title: '', active: false, score: 0, note: null }, { title: 'second' }]
  })
  const select = (...args) => run(['get', 'ranked/modes', '--select', ...args], undefined, mock)
  assert.deepEqual(select('modes.0', '--fields', 'title,active,score,note').data,
    { title: '', active: false, score: 0, note: null })
  assert.equal(select('modes.0.note').data, null)
  assert.deepEqual(select('modes', '--limit', '0').data, [])
  assert.deepEqual(select('modes', '--limit', '1', '--fields', 'score').data, [{ score: 0 }])
  assert.equal(select('modes', '--fields', 'score').status, 2)
  assert.equal(select('modes.0', '--limit', '1').status, 2)
  assert.equal(select('modes.2').status, 2)
  assert.equal(select('modes.0.constructor').status, 2)
})
