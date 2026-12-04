// Build and dev server of the desktop frontend (esbuild). Usage:
//   node scripts/esbuild.mjs build            production bundle in dist/
//   node scripts/esbuild.mjs dev [--port N]   watch + serve dist/ with live reload (Wails dev, Playwright;
//                                             --no-watch builds once, for the e2e matrix)
//   node scripts/esbuild.mjs preview [--port N]   production bundle in node_modules/.preview/, served as is (Playwright)
// CLARAE_E2E=1 makes main.tsx install the in-memory Wails mock (Playwright).
// The style sheets of the lazy chunks are linked by the chunks themselves (lazyStyles): a safety net, it links none today.
import * as esbuild from 'esbuild';
import { createReadStream, existsSync } from 'node:fs';
import { createServer } from 'node:http';
import { copyFile, mkdir, readFile, rm, stat, writeFile } from 'node:fs/promises';
import { dirname, extname, join, normalize, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import {
  baseOptions,
  copyExcalidrawAssets,
  copyTwemojiAssets,
  distDir,
  graphWorkerEntry,
  lazyStyles,
  liveCollab,
} from '@clarae/workbench/build';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const mode = process.argv[2] ?? 'build';
const dev = mode === 'dev';
// `preview` builds the production bundle somewhere else, so it never touches the embedded dist/.
// CLARAE_DIST builds elsewhere: the e2e matrix keeps its own copy. An absolute path is taken as it is, a
// relative one starts at this package (never at the working directory).
const dist = distDir(root, mode === 'preview' ? 'node_modules/.preview' : 'dist');
const portArg = process.argv.indexOf('--port');
const port = portArg > 0 ? Number(process.argv[portArg + 1]) : 5173;
const e2e = process.env['CLARAE_E2E'] === '1';
// CLARAE_COLLAB=1 puts the (off) collaboration code in the build and lets the editor ask for it
// (ADR-0050); without it no Yjs is in any file and a profile cannot switch collaboration on.
const collab = process.env['CLARAE_COLLAB'] === '1';
// CLARAE_AI=1 lets the editor ask for the AI assistant (ADR-0050): the second gate, next to the `ai` flag
// of the Config Profile; a released build is made without it, so a profile cannot switch the assistant on.
const ai = process.env['CLARAE_AI'] === '1';

/**
 * The pages of the app, each with its entry: the workbench (index.html) and the separate window of the
 * terminal (terminal.html, ADR-0064: the core serves it from the same dist/, so it has the same CSP).
 */
const PAGES = [
  { entry: 'src/main.tsx', html: 'index.html' },
  { entry: 'src/terminal.tsx', html: 'terminal.html' },
];

/** Writes dist/index.html and dist/terminal.html with the hashed bundle and stylesheet of each, and copies Excalidraw's fonts. */
const html = {
  name: 'index-html',
  setup(build) {
    build.onEnd(async (result) => {
      if (result.errors.length || !result.metafile) return;
      const url = (p) => '/' + relative(dist, join(root, p)).replaceAll('\\', '/');
      const reload = dev ? '\n    <script src="/dev-reload.js"></script>' : '';
      for (const { entry, html: name } of PAGES) {
        const out = Object.entries(result.metafile.outputs).find(([, o]) => o.entryPoint === entry);
        if (!out) continue;
        const [file, meta] = out;
        const css = meta.cssBundle
          ? `    <link rel="stylesheet" href="${url(meta.cssBundle)}" />\n  `
          : '';
        const script = new RegExp(
          `<script[^>]*src="\\./${entry.replace('.', '\\.')}"[^>]*></script>`,
        );
        const page = (await readFile(join(root, name), 'utf8'))
          .replace('</head>', `${css}</head>`)
          .replace(script, `<script type="module" src="${url(file)}"></script>${reload}`);
        await writeFile(join(dist, name), page);
      }
    });
  },
};

/** Tells the open pages to reload after each successful rebuild (dev only). */
const clients = new Set();
const reload = {
  name: 'reload',
  setup(build) {
    build.onEnd((result) => {
      if (result.errors.length) return;
      for (const res of clients) res.write('event: change\ndata: {}\n\n');
    });
  },
};

const TYPES = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.map': 'application/json',
  '.json': 'application/json',
  '.woff2': 'font/woff2',
  '.woff': 'font/woff',
  '.ttf': 'font/ttf',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.wasm': 'application/wasm',
};

/**
 * Static server for dist/. esbuild's own server refuses Host headers other than localhost/IPs, and
 * Wails proxies the app as "wails.localhost".
 */
function serve(port) {
  const server = createServer(async (req, res) => {
    const path = decodeURIComponent((req.url ?? '/').split('?')[0] ?? '/');
    if (path === '/esbuild') {
      res.writeHead(200, { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache' });
      res.write(': connected\n\n');
      clients.add(res);
      req.on('close', () => clients.delete(res));
      return;
    }
    let file = normalize(join(dist, path === '/' ? 'index.html' : path));
    try {
      if (!file.startsWith(dist) || !(await stat(file)).isFile()) throw new Error('not a file');
    } catch {
      res.writeHead(404).end('not found');
      return;
    }
    res.writeHead(200, {
      'Content-Type': TYPES[extname(file)] ?? 'application/octet-stream',
      'Cache-Control': 'no-store',
    });
    createReadStream(file).pipe(res);
  });
  return new Promise((resolve) => server.listen(port, '127.0.0.1', () => resolve(server)));
}

// E2E builds run the document engines of M36 for real: the Wails mock forwards the office services to the
// same worker the web workbench uses (web/src/workbench/office-worker.ts) over clarae-office.wasm
// (`task wasm-office`), so a spec drives the actual sheet, document, deck and CAD engines on both targets of
// the matrix. Without the module the mock keeps its placeholders.
const officeWasm = resolve(root, '../../../build/wasm/clarae-office.wasm');
const officeEngine = e2e && existsSync(officeWasm);
if (e2e && !officeEngine)
  console.warn(
    `The office module is missing (${officeWasm}): the mock has no document engines. Build it with: task wasm-office`,
  );

const base = baseOptions({ dev });
const options = {
  ...base,
  // The metafile paths (the entry, the sheets of lazyStyles) start at the package, wherever the script is run from.
  absWorkingDir: root,
  entryPoints: { main: join(root, 'src/main.tsx'), terminal: join(root, 'src/terminal.tsx') },
  outdir: dist,
  entryNames: dev ? 'assets/[name]' : 'assets/[name]-[hash]',
  chunkNames: dev ? 'assets/[name]-[hash]' : 'assets/[name]-[hash]',
  assetNames: 'assets/[name]-[hash]',
  publicPath: '/',
  // No source maps in production: dist/ is embedded in the binary (go:embed).
  sourcemap: dev ? 'inline' : false,
  minify: !dev,
  metafile: true,
  logLevel: 'info',
  define: {
    ...base.define,
    'import.meta.env.CLARAE_E2E': JSON.stringify(e2e ? '1' : ''),
    'import.meta.env.CLARAE_COLLAB': JSON.stringify(collab ? '1' : ''),
    'import.meta.env.CLARAE_AI': JSON.stringify(ai ? '1' : ''),
    'import.meta.env.CLARAE_OFFICE_ENGINE': JSON.stringify(officeEngine ? '1' : ''),
  },
  plugins: [
    ...base.plugins,
    liveCollab(collab),
    lazyStyles({ root, dist, entries: PAGES.map((p) => p.entry) }),
    ...(dev ? [html, reload] : [html]),
  ],
};

// The graph layout runs in a worker: a separate, self-contained bundle at a fixed URL.
const workerOptions = {
  absWorkingDir: root,
  entryPoints: { 'layout.worker': graphWorkerEntry },
  outdir: join(dist, 'assets'),
  bundle: true,
  format: 'esm',
  target: options.target,
  tsconfig: options.tsconfig,
  conditions: options.conditions,
  sourcemap: options.sourcemap,
  minify: options.minify,
  logLevel: 'info',
};

// The worker of the document engines, for the mock only (E2E builds): self-contained, at a fixed URL.
const officeWorkerOptions = {
  ...workerOptions,
  entryPoints: { 'office-worker': resolve(root, '../../../web/src/workbench/office-worker.ts') },
  define: { 'import.meta.env.CLARAE_E2E': '"1"' },
};

/** Puts the office module and its worker in dist/ (E2E builds with the module built). */
async function buildOfficeEngine() {
  if (!officeEngine) return;
  await copyFile(officeWasm, join(dist, 'clarae-office.wasm'));
  await esbuild.build(officeWorkerOptions);
}

/**
 * Bundle budget (ADR-0020): what the app loads at start (the entry and its static imports) and
 * everything the build emits except the copied Excalidraw fonts. Raise a limit only on purpose.
 */
const BUDGET = { initialKB: 2000, totalKB: 23000 };

function checkBudget(meta) {
  const outputs = meta.outputs;
  // Every page is in the build: the core opens terminal.html in its own window (ADR-0064) and answers 404 without it.
  for (const { entry, html: name } of PAGES) {
    if (!Object.values(outputs).some((o) => o.entryPoint === entry)) {
      console.error(`The build has no ${name} (entry ${entry}).`);
      process.exit(1);
    }
  }
  const entry = Object.entries(outputs).find(([, o]) => o.entryPoint === 'src/main.tsx')?.[0];
  const seen = new Set();
  const walk = (file) => {
    if (!file || seen.has(file) || !outputs[file]) return;
    seen.add(file);
    for (const i of outputs[file].imports) if (i.kind === 'import-statement') walk(i.path);
  };
  walk(entry);
  const kb = (n) => Math.round(n / 1024);
  const initial = kb([...seen].reduce((n, f) => n + (outputs[f]?.bytes ?? 0), 0));
  const total = kb(Object.values(outputs).reduce((n, o) => n + o.bytes, 0));
  console.log(
    `Bundle: initial ${initial} kB (limit ${BUDGET.initialKB}), total ${total} kB (limit ${BUDGET.totalKB})`,
  );
  if (initial > BUDGET.initialKB || total > BUDGET.totalKB) {
    console.error('Bundle budget exceeded (see ADR-0020).');
    process.exit(1);
  }
}

await rm(dist, { recursive: true, force: true });
await mkdir(dist, { recursive: true });
await copyExcalidrawAssets(dist);
await copyTwemojiAssets(dist);

if (dev) {
  await writeFile(
    join(dist, 'dev-reload.js'),
    "new EventSource('/esbuild').addEventListener('change', () => location.reload());\n",
  );
  const app = await esbuild.context(options);
  const worker = await esbuild.context(workerOptions);
  // --no-watch builds once: the e2e matrix keeps its pages from reloading while sources change.
  const once = process.argv.includes('--no-watch');
  await (once ? app.rebuild() : app.watch());
  await (once ? worker.rebuild() : worker.watch());
  await buildOfficeEngine();
  await serve(port);
  console.log(`Local: http://127.0.0.1:${port}/`);
} else {
  const result = await esbuild.build(options);
  await esbuild.build(workerOptions);
  await buildOfficeEngine();
  checkBudget(result.metafile);
  if (mode === 'preview') {
    await serve(port);
    console.log(`Local: http://127.0.0.1:${port}/`);
  }
}
