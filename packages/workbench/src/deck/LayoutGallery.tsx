// The layouts of the deck as small drawings (ADR-0080): one button each, the layout of the slide pressed.
// Picking one moves the slide to it; its empty placeholders are added by the action.
import { useTranslation } from 'react-i18next';
import { px, type Deck, type Layout } from './model';

function Thumb({ deck, layout }: { deck: Deck; layout: Layout }) {
  const w = px(deck.slideW);
  const h = px(deck.slideH);
  return (
    <svg className="pp-layout-thumb" viewBox={`0 0 ${w} ${h}`} aria-hidden="true" focusable="false">
      <rect x="0" y="0" width={w} height={h} className="pp-layout-paper" />
      {layout.placeholders.map((p, i) =>
        p.xfrm ? (
          <rect
            key={i}
            x={px(p.xfrm.x)}
            y={px(p.xfrm.y)}
            width={px(p.xfrm.cx)}
            height={px(p.xfrm.cy)}
            className="pp-layout-ph"
            strokeWidth={Math.max(w / 80, 2)}
          />
        ) : null,
      )}
    </svg>
  );
}

export function LayoutGallery({
  deck,
  current,
  disabled,
  onPick,
}: {
  deck: Deck;
  current: string;
  disabled: boolean;
  onPick: (layoutId: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="pp-layouts" role="group" aria-label={t('office.deck.pane.layout')}>
      {deck.masters.flatMap((m) =>
        m.layouts.map((l) => (
          <button
            key={l.id}
            type="button"
            className="pp-layout"
            aria-pressed={l.id === current}
            disabled={disabled}
            title={l.name ?? l.id}
            onClick={() => onPick(l.id)}
          >
            <Thumb deck={deck} layout={l} />
            <span>{l.name ?? l.id}</span>
          </button>
        )),
      )}
    </div>
  );
}
