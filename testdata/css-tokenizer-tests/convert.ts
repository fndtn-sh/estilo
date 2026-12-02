import { join } from "node:path";

const packageDir = Bun.argv[2];
if (!packageDir) throw new Error("usage: bun convert.ts <extracted @rmenke/css-tokenizer-tests package dir>");

const corpusPrefix = "export const testCorpus = ";
const source = await Bun.file(join(packageDir, "index.mjs")).text();
if (!source.startsWith(corpusPrefix)) throw new Error("index.mjs does not start with the expected testCorpus export");
const corpus: Record<string, { css: string; tokens: Record<string, unknown>[] }> = JSON.parse(
  source.slice(corpusPrefix.length),
);

function utf8Offsets(name: string, input: string): (number | undefined)[] {
  const offsets: (number | undefined)[] = [0];
  let bytes = 0;
  for (let i = 0; i < input.length; i++) {
    const unit = input.charCodeAt(i);
    const isHigh = unit >= 0xd800 && unit <= 0xdbff;
    const isLow = unit >= 0xdc00 && unit <= 0xdfff;
    const next = input.charCodeAt(i + 1);
    if (isHigh && next >= 0xdc00 && next <= 0xdfff) {
      bytes += 4;
      offsets.push(undefined, bytes);
      i++;
      continue;
    }
    if (isHigh || isLow) throw new Error(`${name}: lone surrogate at UTF-16 index ${i}`);
    bytes += unit < 0x80 ? 1 : unit < 0x800 ? 2 : 3;
    offsets.push(bytes);
  }
  return offsets;
}

function byteOffset(name: string, offsets: (number | undefined)[], index: number): number {
  const offset = offsets[index];
  if (offset === undefined) throw new Error(`${name}: UTF-16 index ${index} is not on a code point boundary`);
  return offset;
}

function encode(value: unknown): string {
  if (typeof value === "number" && Object.is(value, -0)) return "-0";
  if (Array.isArray(value)) return `[${value.map(encode).join(",")}]`;
  if (value === null || typeof value !== "object") return JSON.stringify(value);
  return `{${Object.entries(value)
    .map(([key, field]) => `${JSON.stringify(key)}:${encode(field)}`)
    .join(",")}}`;
}

const lines = Object.keys(corpus)
  .sort()
  .map((name) => {
    const { css: input, tokens } = corpus[name];
    const offsets = utf8Offsets(name, input);
    return encode({
      name,
      input,
      tokens: tokens.map(({ type, startIndex, endIndex, ...fields }) => ({
        type,
        start: byteOffset(name, offsets, startIndex as number),
        end: byteOffset(name, offsets, endIndex as number),
        ...fields,
      })),
    });
  });

await Bun.write(join(import.meta.dir, "cases.jsonl"), `${lines.join("\n")}\n`);
console.log(`wrote ${lines.length} cases`);
