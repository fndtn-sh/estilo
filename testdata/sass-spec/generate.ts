import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { dirname, join, relative } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const [checkoutDir, npmDir] = Bun.argv.slice(2);
if (!checkoutDir || !npmDir) {
  throw new Error("usage: bun generate.ts <sass-spec checkout> <npm dir with sass@1.108.2 and sass-parser@0.5.6>");
}

const requireFromNpm = createRequire(join(npmDir, "/"));
const sass = requireFromNpm("sass");
const sassParser = requireFromNpm("sass-parser");
const sassVersion = requireFromNpm("sass/package.json").version;
const sassParserVersion = requireFromNpm("sass-parser/package.json").version;
if (sassVersion !== "1.108.2" || sassParserVersion !== "0.5.6") {
  throw new Error(`need sass 1.108.2 and sass-parser 0.5.6, found ${sassVersion} and ${sassParserVersion}`);
}

type SpecFile = { bytes: Buffer; archive: string | null };

const specRoot = join(checkoutDir, "spec");
const files = new Map<string, SpecFile>();

function readArchive(archivePath: string) {
  const archive = relative(specRoot, archivePath).slice(0, -".hrx".length);
  const text = readFileSync(archivePath, "utf8");
  const boundary = text.match(/^<=+>/)?.[0];
  if (!boundary) throw new Error(`${archivePath}: no HRX boundary`);
  const separator = `\n${boundary}`;
  const entryStarts = [0];
  for (let at = text.indexOf(separator); at !== -1; at = text.indexOf(separator, at + 1)) {
    const after = text[at + separator.length];
    if (after === undefined || after === " " || after === "\n") entryStarts.push(at + 1);
  }
  entryStarts.forEach((start, i) => {
    const end = i + 1 < entryStarts.length ? entryStarts[i + 1] - 1 : text.length;
    const entry = text.slice(start + boundary.length, end);
    if (!entry.startsWith(" ")) return;
    const headerEnd = entry.indexOf("\n");
    const name = (headerEnd === -1 ? entry : entry.slice(0, headerEnd)).slice(1);
    if (name.endsWith("/")) return;
    const body = headerEnd === -1 ? "" : entry.slice(headerEnd + 1);
    files.set(join(archive, name), { bytes: Buffer.from(body, "utf8"), archive });
  });
}

function readTree(dir: string) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) readTree(path);
    else if (entry.name.endsWith(".hrx")) readArchive(path);
    else files.set(relative(specRoot, path), { bytes: readFileSync(path), archive: null });
  }
}

readTree(specRoot);

const filesByDir = new Map<string, Map<string, SpecFile>>();
const dirsWithCssOrSass = new Set<string>();
for (const [path, file] of files) {
  const dir = dirname(path);
  if (!filesByDir.has(dir)) filesByDir.set(dir, new Map());
  filesByDir.get(dir)!.set(path.slice(dir.length + 1), file);
  const isOutput = path.slice(dir.length + 1).startsWith("output");
  if (isOutput || !/\.(css|sass)$/.test(path)) continue;
  for (let ancestor = dir; ancestor !== "."; ancestor = dirname(ancestor)) dirsWithCssOrSass.add(ancestor);
}

const utf8 = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true });
function decode(bytes: Buffer): string | null {
  try {
    return utf8.decode(bytes);
  } catch {
    return null;
  }
}

function runMode(dir: string): "todo" | "ignore" | "run" {
  const entries = { ":todo": [] as string[], ":ignore_for": [] as string[] };
  for (let ancestor = dir; ; ancestor = dirname(ancestor)) {
    const options = filesByDir.get(ancestor)?.get("options.yml");
    if (options) {
      const data = Bun.YAML.parse(options.bytes.toString("utf8")) ?? {};
      entries[":todo"].push(...(data[":todo"] ?? []));
      entries[":ignore_for"].push(...(data[":ignore_for"] ?? []));
    }
    if (ancestor === ".") break;
  }
  if (entries[":ignore_for"].some((item) => item.includes("dart-sass"))) return "ignore";
  if (entries[":todo"].some((item) => item.includes("dart-sass"))) return "todo";
  return "run";
}

function expectation(dirFiles: Map<string, SpecFile>): "success" | "error" | null {
  if (dirFiles.has("output-dart-sass.css")) return "success";
  if (dirFiles.has("error-dart-sass")) return "error";
  if (dirFiles.has("output.css")) return "success";
  if (dirFiles.has("error")) return "error";
  return null;
}

const firstLine = (message: string) => message.split("\n", 1)[0];

const diskRoot = mkdtempSync(join(tmpdir(), "sass-spec-"));
const compileOptions = (url: URL) => ({ url, loadPaths: [diskRoot], logger: sass.Logger.silent });

function reachesEvaluation(input: string, url: URL): boolean {
  let evaluated = false;
  const probe = () => {
    evaluated = true;
    return sass.sassNull;
  };
  try {
    sass.compileString(`$estilo-probe: estilo-probe();\n${input}`, {
      ...compileOptions(url),
      functions: { "estilo-probe()": probe },
    });
  } catch {}
  return evaluated;
}

for (const [path, file] of files) {
  const name = path.slice(dirname(path).length + 1);
  if (name.startsWith("output") || !/\.(scss|sass|css)$/.test(name)) continue;
  mkdirSync(join(diskRoot, dirname(path)), { recursive: true });
  writeFileSync(join(diskRoot, path), file.bytes);
}

const counts = {
  specDirs: 0,
  indented: 0,
  todo: 0,
  ignore: 0,
  noExpectation: 0,
  containsCssOrSass: 0,
  loadsCssOrSass: 0,
  invalidUtf8: 0,
  acceptSpecs: 0,
  acceptPartials: 0,
  reject: 0,
  successButCompileFails: 0,
  errorButCompiles: 0,
  errorInLoadedFile: 0,
  compileTimeErrors: 0,
  acceptButSassParserRejects: 0,
  messagesDiffer: 0,
  sassParserRejectsEvaluationError: 0,
  sassParserRejectsLoadedFileError: 0,
};
const disagreements: Record<string, string[]> = {
  acceptButSassParserRejects: [],
  messagesDiffer: [],
  sassParserRejectsEvaluationError: [],
  sassParserRejectsLoadedFileError: [],
};
const notes: string[] = [];
const accept = new Map<string, string>();
const reject: { spec: string; input: string; message: string }[] = [];

const specDirs = [...filesByDir.keys()].filter((dir) => {
  const dirFiles = filesByDir.get(dir)!;
  return dirFiles.has("input.scss") || dirFiles.has("input.sass");
});

for (const spec of specDirs.sort()) {
  counts.specDirs++;
  const dirFiles = filesByDir.get(spec)!;
  if (dirFiles.has("input.sass")) {
    counts.indented++;
    continue;
  }
  const mode = runMode(spec);
  if (mode !== "run") {
    counts[mode]++;
    continue;
  }
  const expected = expectation(dirFiles);
  if (!expected) {
    counts.noExpectation++;
    continue;
  }
  if (dirsWithCssOrSass.has(spec)) {
    counts.containsCssOrSass++;
    continue;
  }
  const input = decode(dirFiles.get("input.scss")!.bytes);
  if (input === null) {
    counts.invalidUtf8++;
    continue;
  }

  const url = pathToFileURL(join(diskRoot, spec, "input.scss"));
  let sassParserMessage: string | null = null;
  try {
    sassParser.scss.parse(input);
  } catch (error) {
    sassParserMessage = firstLine(String((error as Error).message)).replace(/^Error: /, "");
  }

  let loadedUrls: URL[];
  try {
    ({ loadedUrls } = sass.compileString(input, compileOptions(url)));
  } catch (error) {
    const { sassMessage, span } = error as { sassMessage?: string; span?: { url?: URL } };
    if (sassMessage === undefined) throw error;
    if (expected === "success") {
      counts.successButCompileFails++;
      notes.push(`${spec}: expects success but fails with "${firstLine(sassMessage)}"`);
      continue;
    }
    if (span?.url?.href !== url.href) {
      counts.errorInLoadedFile++;
      if (sassParserMessage !== null) {
        counts.sassParserRejectsLoadedFileError++;
        disagreements.sassParserRejectsLoadedFileError.push(spec);
      }
      continue;
    }
    if (sassParserMessage === null) {
      counts.compileTimeErrors++;
      continue;
    }
    const message = firstLine(sassMessage);
    const phase = reachesEvaluation(input, url) ? "evaluation" : "parse";
    if (sassParserMessage !== message) {
      counts.messagesDiffer++;
      disagreements.messagesDiffer.push(
        `${spec}: compiler "${message}" (${phase}), sass-parser "${sassParserMessage}"`,
      );
      continue;
    }
    if (phase === "evaluation") {
      counts.sassParserRejectsEvaluationError++;
      disagreements.sassParserRejectsEvaluationError.push(`${spec}: "${message}"`);
      continue;
    }
    counts.reject++;
    reject.push({ spec, input, message });
    continue;
  }

  if (expected === "error") {
    counts.errorButCompiles++;
    notes.push(`${spec}: expects an error but compiles`);
    continue;
  }
  const loaded = loadedUrls
    .filter((loadedUrl) => loadedUrl.protocol === "file:" && loadedUrl.href !== url.href)
    .map((loadedUrl) => relative(diskRoot, fileURLToPath(loadedUrl)));
  const loadedOther = loaded.filter((path) => !path.endsWith(".scss"));
  if (loadedOther.length) {
    counts.loadsCssOrSass++;
    continue;
  }
  if (sassParserMessage !== null) {
    counts.acceptButSassParserRejects++;
    disagreements.acceptButSassParserRejects.push(`${spec}: "${sassParserMessage}"`);
  }
  counts.acceptSpecs++;
  accept.set(spec, input);
  const { archive } = dirFiles.get("input.scss")!;
  for (const path of loaded) {
    const file = files.get(path);
    if (!file) throw new Error(`${spec}: loaded ${path}, which is not in sass-spec`);
    if (file.archive !== null && file.archive !== archive) notes.push(`${spec}: loads ${path} from another archive`);
    if (accept.has(path)) continue;
    const text = decode(file.bytes);
    if (text === null) throw new Error(`${spec}: loaded ${path}, which is not valid UTF-8`);
    counts.acceptPartials++;
    accept.set(path, text);
  }
}

rmSync(diskRoot, { recursive: true, force: true });

const byPath = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0);
const jsonl = (rows: object[]) => rows.map((row) => JSON.stringify(row)).join("\n") + "\n";
writeFileSync(
  join(import.meta.dir, "accept.jsonl"),
  jsonl([...accept.keys()].sort(byPath).map((spec) => ({ spec, input: accept.get(spec) }))),
);
writeFileSync(join(import.meta.dir, "reject.jsonl"), jsonl(reject.sort((a, b) => byPath(a.spec, b.spec))));

console.log(JSON.stringify({ counts, disagreements, notes }, null, 2));
