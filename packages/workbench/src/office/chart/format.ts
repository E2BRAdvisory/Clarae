// The text of a number on a chart axis or a label (ADR-0081): the few things of a number format code that
// matter on a chart (decimals, thousands, percent, a currency sign), and a short general form otherwise.

/** A number in the "General" form, short enough for an axis. */
export function general(v: number): string {
  if (!Number.isFinite(v)) return '';
  if (v === 0) return '0';
  const a = Math.abs(v);
  if (a >= 1e9 || a < 1e-4) return v.toExponential(2).replace(/\.?0+e/, 'e');
  const digits = a >= 100 ? 0 : a >= 1 ? 2 : 4;
  return String(Number(v.toFixed(digits)));
}

/** The text of `v` under a format code of the file (the engine's own cell format is not asked: it is a label). */
export function formatValue(v: number, code?: string): string {
  if (!Number.isFinite(v)) return '';
  const fmt = (code ?? '').split(';')[0]?.trim() ?? '';
  if (
    fmt === '' ||
    /^general$/i.test(fmt) ||
    /[dmyhs]/i.test(fmt.replace(/"[^"]*"|\[[^\]]*\]/g, ''))
  )
    return general(v);
  const bare = fmt.replace(/"[^"]*"|\[[^\]]*\]|\\./g, '');
  const percent = bare.includes('%');
  const dec = /\.(0+|#+)/.exec(bare)?.[1]?.length ?? 0;
  const x = percent ? v * 100 : v;
  let text = Math.abs(x).toLocaleString('en-US', {
    minimumFractionDigits: /\.0/.test(bare) ? dec : 0,
    maximumFractionDigits: dec,
    useGrouping: bare.includes(','),
  });
  if (x < 0 && Number(text.replace(/[^0-9.]/g, '')) !== 0) text = '-' + text;
  const cur = /(?:\[\$([^\]-]*)[^\]]*\])|"([^"]*)"|([$€£¥])/.exec(fmt);
  const sign = cur?.[1] ?? cur?.[3];
  if (sign && !/^[a-z]/i.test(sign)) text = sign + text;
  else if (cur?.[2]) text = fmt.startsWith('"') ? cur[2] + text : text + cur[2];
  return percent ? text + '%' : text;
}
