// Copy and paste of the document editor. The copied HTML carries the attributes of the nodes
// (data-pm) so that a copy inside a document keeps its opaque tokens. Those tokens, the numbering
// ids and the relationships of pictures belong to one engine session: pasted into another document
// (or from anywhere that merely looks like our HTML) they would point at someone else's XML or
// pictures. So the copy is stamped with the session, and a paste from any other session is
// stripped of everything the session owns.
import { DOMSerializer } from '@milkdown/kit/prose/model';
import { schema } from './schema';

const STAMP = 'data-td-session';
/** Keys of data-pm that name something inside one session's package. */
const SESSION_KEYS = ['opaque', 'numId'];

/** The serializer of copied content: the schema's own, with the session stamped on the top elements. */
export function sessionSerializer(token: string): DOMSerializer {
  const base = DOMSerializer.fromSchema(schema);
  const serializer = new DOMSerializer(base.nodes, base.marks);
  const inner = serializer.serializeFragment.bind(serializer);
  serializer.serializeFragment = (fragment, options, target) => {
    const out = inner(fragment, options, target);
    for (const child of Array.from(out.childNodes)) {
      if (child instanceof Element) child.setAttribute(STAMP, token);
    }
    return out;
  };
  return serializer;
}

/**
 * The pasted HTML as this session may take it. Ours (stamped with this session's token) and HTML
 * that carries no data-pm at all pass unchanged. Any other HTML with data-pm loses the opaque
 * tokens and numbering ids, its pictures (their relationship names another package) and its
 * opaque atoms, which become their visible text.
 */
export function transformPastedHtml(html: string, token: string): string {
  if (!html.includes('data-pm')) return html;
  if (html.includes(STAMP + '="' + token + '"')) return html;
  const doc = new window.DOMParser().parseFromString(html, 'text/html');
  for (const el of Array.from(doc.body.querySelectorAll('[data-pm]'))) {
    if (!el.isConnected) continue;
    if (el.tagName === 'IMG') {
      el.remove();
      continue;
    }
    if (el.classList.contains('td-opaque') || el.classList.contains('td-opaque-block')) {
      const text = doc.createTextNode(el.textContent ?? '');
      if (el.classList.contains('td-opaque-block')) {
        const p = doc.createElement('p');
        p.append(text);
        el.replaceWith(p);
      } else el.replaceWith(text);
      continue;
    }
    let data: Record<string, unknown> = {};
    try {
      const v: unknown = JSON.parse(el.getAttribute('data-pm') ?? '{}');
      if (v && typeof v === 'object' && !Array.isArray(v)) data = v as Record<string, unknown>;
    } catch {
      el.removeAttribute('data-pm');
      continue;
    }
    for (const k of SESSION_KEYS) delete data[k];
    if (Object.keys(data).length > 0) el.setAttribute('data-pm', JSON.stringify(data));
    else el.removeAttribute('data-pm');
  }
  for (const el of Array.from(doc.body.querySelectorAll('[' + STAMP + ']')))
    el.removeAttribute(STAMP);
  return doc.body.innerHTML;
}
