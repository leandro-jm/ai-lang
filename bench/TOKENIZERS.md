# Comparing code length with four tokenizers

`tokenize.mjs` counts tokens in existing text. It reads a JSON array of UTF-8 strings from standard input and returns a JSON object with one array of counts per tokenizer, in input order.

Each string is measured separately. To measure a prompt that combines several passages, pass the final prompt as a single string, including all delimiters and line breaks. Counting each passage separately and adding the results can give a different total.

## Reproducing the counts

Use Bash, npm and Node.js 22 or later. The original run used Node.js 24.24.0. From the project root, run the commands below. The first command downloads the packages pinned in `bench/package-lock.json`. After installation, counting works offline without a model or API key.

```bash
npm ci --prefix bench --ignore-scripts --no-audit --no-fund
printf '%s\n' '["","Hello world!","fn x(n)=n+10\n","We have 12,345 café bookings.","A light bulb costs £4. 💡"]' | node bench/tokenize.mjs
```

The control sample should produce the following output.

```json
{"o200k_base":[0,3,8,9,9],"cl100k_base":[0,3,8,9,9],"llama3":[0,3,8,9,9],"qwen3":[0,3,9,12,9]}
```

## Tokenizer settings

| Key | Implementation and version | Settings |
|---|---|---|
| `o200k_base` | [gpt-tokenizer 4.1.2](https://www.npmjs.com/package/gpt-tokenizer/v/4.1.2) | `encode` from `encoding/o200k_base` |
| `cl100k_base` | [gpt-tokenizer 4.1.2](https://www.npmjs.com/package/gpt-tokenizer/v/4.1.2) | `encode` from `encoding/cl100k_base` |
| `llama3` | [llama3-tokenizer-js 1.2.0](https://github.com/belladoreai/llama3-tokenizer-js) | `bos: false`, `eos: false` |
| `qwen3` | [@lenml/tokenizer-qwen3 3.7.2](https://www.npmjs.com/package/@lenml/tokenizer-qwen3/v/3.7.2) | `fromPreTrained()` loads the local vocabulary bundled with the package. Encoding uses `add_special_tokens: false`. |

The script adds neither system instructions nor markers at the beginning or end of a sequence. Each library applies its own vocabulary rules, including any internal normalization. Use plain text without reserved chat markers.

The script checks two control strings on every run. Different vocabularies can yield the same token count for some inputs.

## Interpreting the results

The four arrays measure text length using local, third-party implementations. A hosted model may use a different vocabulary, tokenization rules or chat format.

To assess how well a model understands a language, measure how successfully it generates and corrects code. Account for instructions, errors and retries. A smaller file alone tells you little about the actual bill, inference time or success rate.
