import { writeFile } from 'node:fs/promises'

const response = await fetch('https://fnapi.osirion.gg/openapi.json')
if (!response.ok) throw Error('OpenAPI HTTP ' + response.status)
const api = await response.json()

function resolve(schema) {
  if (schema.$ref) return resolve(api.components.schemas[schema.$ref.split('/').pop()])
  if (schema.items) return { ...schema, items: resolve(schema.items) }
  if (schema.oneOf) return { ...schema, oneOf: schema.oneOf.map(resolve) }
  return schema
}

const catalog = {}
for (const [path, {get}] of Object.entries(api.paths)) {
  if (!get || !path.startsWith('/v1/')) continue
  const parameters = {}
  for (const param of get.parameters ?? []) {
    if (param.in !== 'query') throw Error('Unsupported parameter ' + param.name)
    parameters[param.name] = {
      required: Boolean(param.required),
      description: param.description,
      explode: param.explode,
      schema: resolve(param.schema)
    }
  }
  const output = resolve(get.responses[200].content['application/json'].schema)
  catalog[path.slice(4)] = {
    description: get.description, parameters, responseFields: Object.keys(output.properties)
  }
}
await writeFile('catalog.json', JSON.stringify(catalog, null, 2) + '\n')
