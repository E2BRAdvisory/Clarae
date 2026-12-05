import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render } from '@testing-library/react';
import { Fragment, Slice } from '@milkdown/kit/prose/model';
import type { EditorView } from '@milkdown/kit/prose/view';
import { initI18n } from '../i18n';
import { HeaderFooterZone } from './HeaderFooterZone';
import { emptyPartDoc, hasImage } from './headerFooter';
import { schema } from './schema';

beforeEach(() => initI18n('en'));
afterEach(cleanup);

function mount() {
  let view: EditorView | null = null;
  const onTransaction = vi.fn();
  render(
    <HeaderFooterZone
      kind="header"
      part={{
        doc: emptyPartDoc(),
        original: null,
        present: false,
        inherited: false,
        locked: false,
        touched: false,
      }}
      viewKey="header:default:t"
      locked={false}
      editing
      token="t"
      images={null}
      onEnter={() => undefined}
      onExit={() => undefined}
      onFocus={() => undefined}
      onTransaction={onTransaction}
      onView={(v) => {
        view = v;
      }}
    />,
  );
  return { view: () => view!, onTransaction };
}

const img = () => schema.node('image', { rId: 'rId1', width: 10, height: 10 });

describe('HeaderFooterZone and pictures', () => {
  it('drops a picture that is pasted or dropped, keeping the text around it', () => {
    const { view } = mount();
    const slice = new Slice(
      Fragment.from(schema.node('paragraph', null, [schema.text('a'), img(), schema.text('b')])),
      0,
      0,
    );
    const filtered = view().someProp('transformPasted', (f) => f(slice, view(), false)) as Slice;
    expect(filtered.content.textBetween(0, filtered.content.size)).toBe('ab');
    expect(hasImage(schema.node('doc', null, [filtered.content.firstChild!]))).toBe(false);
  });

  it('refuses any transaction that would put a picture in the part', () => {
    const { view, onTransaction } = mount();
    const v = view();
    v.dispatch(v.state.tr.replaceSelectionWith(img()));
    expect(hasImage(v.state.doc)).toBe(false);
    expect(onTransaction).not.toHaveBeenCalled();
    // text still goes in
    v.dispatch(v.state.tr.insertText('ok'));
    expect(v.state.doc.textContent).toBe('ok');
    expect(onTransaction).toHaveBeenCalledWith(v, true);
  });
});
