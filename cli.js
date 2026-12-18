#!/usr/bin/env node
import { parseArgs } from 'node:util'
import { readFileSync } from 'node:fs'
const catalog = JSON.parse(readFileSync(new URL('./catalog.json', import.meta.url), 'utf8'))

function fail(message, code = 2, details = {}) {
  throw Object.assign(new Error(message), { exit: code, details })
}

function valid(value, schema) {
  if (schema.oneOf) return schema.oneOf.some(option => valid(value, option))
  if (schema.type === 'array') {
    return Array.isArray(value) && value.length >= (schema.minItems ?? 0)
      && value.length <= (schema.maxItems ?? Infinity)
      && value.every(item => valid(item, schema.items))
  }
  if (typeof value !== schema.type) return false
  if (schema.enum && !schema.enum.includes(value)) return false
  if (schema.type === 'number') {
    return Number.isInteger(value) && value >= schema.minimum && value <= schema.maximum
  }
  if (schema.type === 'string') {
    const length = Array.from(value).length
    return length >= (schema.minLength ?? 0) && length <= (schema.maxLength ?? Infinity)
      && (!schema.pattern || new RegExp(schema.pattern).test(value))
  }
  return true
}

function prepare(name, parameters, raw = '{}') {
  const params = JSON.parse(raw === '-' ? readFileSync(0, 'utf8') : raw)
  if (!params || typeof params !== 'object' || Array.isArray(params)) fail('Expected JSON object')
  const url = new URL('https://fnapi.osirion.gg/v1/' + name)
  for (const key of Object.keys(params)) {
    if (!Object.hasOwn(parameters, key)) fail('Unknown parameter ' + key)
  }
  for (const [key, param] of Object.entries(parameters)) {
    if (!Object.hasOwn(params, key)) {
      if (param.required) fail('Missing parameter ' + key)
      continue
    }
    const value = params[key]
    if (!valid(value, param.schema)) fail('Invalid parameter ' + key, 2, { expected: param.schema })
    const entries = Array.isArray(value) && param.explode ? value : [String(value)]
    for (const entry of entries) url.searchParams.append(key, entry)
  }
  if (params.surfaceType === 'PLAYER_PAGE' && !params.playerPageId) fail('Missing playerPageId')
  if (name === 'news' && params.linkCode && params.mode !== 'creative') fail('linkCode requires mode=creative')
  return url
}

async function request(url) {
  try {
    const response = await fetch(url, { signal: AbortSignal.timeout(30000), redirect: 'manual' })
    const { status } = response
    const data = await response.json().catch(error => {
      if (response.ok) throw error
      return null
    })
    if (!response.ok || data?.success === false) {
      const message = typeof data?.errorMessage === 'string' ? data.errorMessage : 'Osirion HTTP ' + status
      fail(message, status === 429 ? 4 : 3, {
        status, apiCode: data?.errorCode, retryAfter: response.headers.get('retry-after')
      })
    }
    if (!data || typeof data !== 'object') fail('Osirion API error', 3, { status })
    return data
  } catch (error) {
    if (error.exit) throw error
    if (error instanceof SyntaxError) fail('Invalid JSON response', 3)
    fail(error.message, 5)
  }
}

function field(row, key) {
  if (!row || typeof row !== 'object' || !Object.hasOwn(row, key)) fail('Missing field ' + key)
  return row[key]
}

async function main() {
  const { positionals, values } = parseArgs({
    allowPositionals: true,
    options: {
      help: { type: 'boolean', short: 'h' },
      params: { type: 'string' },
      select: { type: 'string' },
      fields: { type: 'string' },
      limit: { type: 'string' },
      'dry-run': { type: 'boolean' }
    }
  })
  const [command, name] = positionals
  if (values.help || !process.argv.slice(2).length) {
    return { usage: ['osirion list', 'osirion schema NAME', 'osirion get NAME [--params JSON|-] [--dry-run] [--select PATH] [--limit N] [--fields KEY,...]'] }
  }
  if (command !== 'get' && Object.keys(values).length) fail('Options require get')
  if (command === 'list' && positionals.length === 1) {
    return { operations: Object.entries(catalog).map(([name, op]) => ({ name, description: op.description })) }
  }
  if (positionals.length !== 2 || !Object.hasOwn(catalog, name)) fail('Expected an operation from osirion list')
  const operation = catalog[name]
  if (command === 'schema') return { name, ...operation }
  if (command !== 'get') fail('Expected list, schema or get')
  if (values.limit !== undefined && (!/^\d+$/.test(values.limit) || !Number.isSafeInteger(Number(values.limit)))) {
    fail('Expected a non-negative integer for --limit')
  }
  if (values.select?.split('.').includes('') || values.fields?.split(',').includes('')) fail('Empty field')
  const url = prepare(name, operation.parameters, values.params)
  if (values['dry-run']) return { method: 'GET', url }
  let data = await request(url)
  const { select, fields, limit } = values
  if (select === undefined && fields === undefined && limit === undefined) return data
  if (select) {
    for (const key of select.split('.')) data = field(data, key)
  }
  if (limit) {
    if (!Array.isArray(data)) fail('--limit requires an array')
    data = data.slice(0, Number(limit))
  }
  if (fields) {
    const keys = fields.split(',')
    const project = row => Object.fromEntries(keys.map(key => [key, field(row, key)]))
    data = Array.isArray(data) ? data.map(project) : project(data)
  }
  return { data }
}

try {
  console.log(JSON.stringify(await main()))
} catch (error) {
  process.exitCode = error.exit ?? 2
  console.error(JSON.stringify({ error: { code: process.exitCode, message: error.message, ...error.details } }))
}
