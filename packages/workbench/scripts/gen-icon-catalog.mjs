// Generates the icon catalogs of the custom file and folder icons (src/icons/catalog/*.json, ADR-0071):
// Material Icons "Outlined" (@mui/icons-material, Apache-2.0) and Font Awesome Free solid and regular
// (@fortawesome/free-*-svg-icons, icons CC BY 4.0). Only the SVG path data is copied; the catalogs are
// loaded lazily by src/icons/catalog.ts (their own chunks, no network: offline and CSP-safe).
// Run `yarn gen:icon-catalog` after upgrading one of the packages.
//
// Formats: MUI  { "w": 24, "h": 24, "icons": { "<Name>": ["<d>", "~<d with even-odd fill>"] } }
//          FA   { "h": 512, "icons": { "<name>": [<width>, "<d>"] } }
import { existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const out = join(here, '../src/icons/catalog');
mkdirSync(out, { recursive: true });

const moduleDir = (pkg) =>
  [join(here, '../node_modules'), join(here, '../../../node_modules')]
    .map((d) => join(d, pkg))
    .find((d) => existsSync(d));

const num = (props, key) => Number(new RegExp(`\\b${key}: "([^"]+)"`).exec(props)?.[1]);

/** A circle or an ellipse as path data (two arcs). */
function ellipse(cx, cy, rx, ry) {
  const n = (x) => +x.toFixed(3);
  return `M${n(cx - rx)} ${n(cy)}a${n(rx)} ${n(ry)} 0 1 0 ${n(2 * rx)} 0a${n(rx)} ${n(ry)} 0 1 0 ${n(-2 * rx)} 0z`;
}

function muiIcons() {
  const dir = moduleDir('@mui/icons-material/esm');
  if (!dir) throw new Error('@mui/icons-material is not installed (yarn install)');
  const icons = {};
  for (const f of readdirSync(dir)
    .filter((n) => n.endsWith('Outlined.js'))
    .sort()) {
    const src = readFileSync(join(dir, f), 'utf8');
    // The even-odd rule is set on a path, or on a group that holds every path of the icon.
    const groupEvenOdd = /_jsxs?\("g", \{\s*fillRule: "evenodd"/.test(src);
    const parts = [];
    for (const [, tag, props] of src.matchAll(/_jsx\("(path|circle|ellipse)", \{([^}]*)\}/g)) {
      let d;
      if (tag === 'path') d = /\bd: "([^"]+)"/.exec(props)?.[1];
      else if (tag === 'circle')
        d = ellipse(num(props, 'cx'), num(props, 'cy'), num(props, 'r'), num(props, 'r'));
      else d = ellipse(num(props, 'cx'), num(props, 'cy'), num(props, 'rx'), num(props, 'ry'));
      if (!d || d.includes('NaN')) continue;
      parts.push(groupEvenOdd || /fillRule: "evenodd"/.test(props) ? '~' + d : d);
    }
    if (parts.length) icons[f.slice(0, -'Outlined.js'.length)] = parts;
  }
  return { w: 24, h: 24, icons };
}

async function faIcons(pkg) {
  const dir = moduleDir(pkg);
  if (!dir) throw new Error(`${pkg} is not installed (yarn install)`);
  const mod = await import(join(dir, 'index.mjs'));
  const icons = {};
  const all = Object.values(mod).filter((v) => v && typeof v === 'object' && v.iconName);
  for (const { iconName, icon } of all.sort((a, b) => a.iconName.localeCompare(b.iconName))) {
    const [width, height, , , data] = icon;
    if (height !== 512) throw new Error(`${pkg} ${iconName}: height ${height}, expected 512`);
    const d = Array.isArray(data) ? data.join(' ') : data;
    icons[iconName] ??= [width, d];
  }
  return { h: 512, icons };
}

const sets = {
  'mui-outlined': muiIcons(),
  'fa-solid': await faIcons('@fortawesome/free-solid-svg-icons'),
  'fa-regular': await faIcons('@fortawesome/free-regular-svg-icons'),
};
for (const [name, data] of Object.entries(sets)) {
  const text = JSON.stringify(data);
  writeFileSync(join(out, `${name}.json`), text + '\n');
  console.log(
    `${name}: ${Object.keys(data.icons).length} icons, ${Math.round(text.length / 1024)} KB`,
  );
}
