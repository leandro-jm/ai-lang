// Node.js 22+. JSON input and output. No chat templates or network requests.
import { readFileSync } from 'node:fs'
import { encode as o200k } from 'gpt-tokenizer/encoding/o200k_base'
import { encode as cl100k } from 'gpt-tokenizer/encoding/cl100k_base'
import llama from 'llama3-tokenizer-js'
import { fromPreTrained } from '@lenml/tokenizer-qwen3'

const texts = JSON.parse(readFileSync(0, 'utf8'))
if (!Array.isArray(texts) || texts.some(s => typeof s !== 'string'))
  throw new TypeError('Expected a JSON array of strings')
const qwen = fromPreTrained()
const counters = {
  o200k_base: text => o200k(text).length,
  cl100k_base: text => cl100k(text).length,
  llama3: text => llama.encode(text, { bos: false, eos: false }).length,
  qwen3: text => qwen.encode(text, { add_special_tokens: false }).length,
}
const result = {}
for (const [name, count] of Object.entries(counters)) {
  if (count('') !== 0 || count('Hello world!') !== 3)
    throw new Error('Unexpected control count for ' + name)
  result[name] = texts.map(count)
}
console.log(JSON.stringify(result))
