// The toolbar of the deck editor: undo, slides, insert, arrange, format, present. Every button is an
// action on the tab's store (actions.ts); the ones that edit are off in a read-only presentation.
import { useRef, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useStore } from 'zustand';
import { Icon } from '../shell/icons';
import { dialog } from '../ui/dialogs';
import type { DeckActions } from './actions';
import { PRESETS, colorHex, takesText } from './model';
import type { DeckStore } from './store';

function Btn({
  label,
  onClick,
  disabled,
  pressed,
  children,
}: {
  label: string;
  onClick: () => void;
  disabled?: boolean;
  pressed?: boolean;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      className="pp-tool"
      aria-label={label}
      title={label}
      aria-pressed={pressed}
      disabled={disabled}
      onClick={onClick}
    >
      {children}
    </button>
  );
}

export function Toolbar({
  ds,
  actions,
  readOnly,
  present,
}: {
  ds: DeckStore;
  actions: DeckActions;
  readOnly: boolean;
  present: (fromStart: boolean) => void;
}) {
  const { t } = useTranslation();
  const deck = useStore(ds.store, (s) => s.deck);
  const slideId = useStore(ds.store, (s) => s.slideId);
  const selection = useStore(ds.store, (s) => s.selection);
  const canUndo = useStore(ds.store, (s) => s.canUndo);
  const canRedo = useStore(ds.store, (s) => s.canRedo);
  const picture = useRef<HTMLInputElement>(null);
  const slide = deck.slides.find((s) => s.id === slideId);
  const picked = slide?.shapes.filter((s) => selection.includes(s.id)) ?? [];
  const anyShape = picked.length > 0;
  const textual = picked.some((s) => takesText(s));
  const fillable = picked.some((s) => s.kind === 'shape' || s.kind === 'textbox');
  const firstFill = picked.find((s) => s.fill?.type === 'solid')?.fill?.color;
  const layouts = deck.masters.flatMap((m) => m.layouts);
  const off = readOnly;

  return (
    <div className="cv-toolbar pp-toolbar" role="toolbar" aria-label={t('office.deck.tools')}>
      <Btn label={t('office.deck.undo')} onClick={() => actions.undo()} disabled={off || !canUndo}>
        <Icon name="undo" />
      </Btn>
      <Btn label={t('office.deck.redo')} onClick={() => actions.redo()} disabled={off || !canRedo}>
        <Icon name="redo" />
      </Btn>
      <span className="cv-sep" />
      <Btn label={t('office.deck.newSlide')} onClick={() => actions.addSlide()} disabled={off}>
        <Icon name="plus" size={16} /> {t('office.deck.newSlideShort')}
      </Btn>
      <select
        aria-label={t('office.deck.layout')}
        disabled={off}
        value=""
        onChange={(e) => {
          if (e.target.value) actions.addSlide(e.target.value);
        }}
      >
        <option value="">{t('office.deck.newFromLayout')}</option>
        {layouts.map((l) => (
          <option key={l.id} value={l.id}>
            {l.name ?? l.id}
          </option>
        ))}
      </select>
      <Btn
        label={t('office.deck.duplicateSlide')}
        onClick={() => actions.duplicateSlide()}
        disabled={off}
      >
        {t('office.deck.duplicateShort')}
      </Btn>
      <Btn
        label={t('office.deck.deleteSlide')}
        onClick={() => actions.deleteSlide()}
        disabled={off || deck.slides.length <= 1}
      >
        <Icon name="delete" size={16} />
      </Btn>
      <Btn label={t('office.deck.slideUp')} onClick={() => actions.moveSlide(-1)} disabled={off}>
        <Icon name="arrowUp" size={16} />
      </Btn>
      <Btn label={t('office.deck.slideDown')} onClick={() => actions.moveSlide(1)} disabled={off}>
        <Icon name="arrowDown" size={16} />
      </Btn>
      <span className="cv-sep" />
      <Btn label={t('office.deck.addText')} onClick={() => actions.addTextbox()} disabled={off}>
        {t('office.deck.textShort')}
      </Btn>
      <select
        aria-label={t('office.deck.addShape')}
        disabled={off}
        value=""
        onChange={(e) => {
          if (e.target.value) actions.addShape(e.target.value);
        }}
      >
        <option value="">{t('office.deck.shapeShort')}</option>
        {PRESETS.map((g) => (
          <option key={g} value={g}>
            {t(`office.deck.geom.${g}`)}
          </option>
        ))}
      </select>
      <Btn
        label={t('office.deck.addImage')}
        onClick={() => picture.current?.click()}
        disabled={off}
      >
        <Icon name="image" size={16} />
      </Btn>
      <input
        ref={picture}
        type="file"
        hidden
        accept="image/png,image/jpeg,image/gif"
        data-testid="deck-image-input"
        onChange={(e) => {
          const f = e.target.files?.[0];
          e.target.value = '';
          if (f) void actions.addPicture(f).catch((err: unknown) => dialog.error(err));
        }}
      />
      <span className="cv-sep" />
      <Btn
        label={t('office.deck.front')}
        onClick={() => actions.zOrder('front')}
        disabled={off || !anyShape}
      >
        {t('office.deck.frontShort')}
      </Btn>
      <Btn
        label={t('office.deck.forward')}
        onClick={() => actions.zOrder('forward')}
        disabled={off || !anyShape}
      >
        {t('office.deck.forwardShort')}
      </Btn>
      <Btn
        label={t('office.deck.backward')}
        onClick={() => actions.zOrder('backward')}
        disabled={off || !anyShape}
      >
        {t('office.deck.backwardShort')}
      </Btn>
      <Btn
        label={t('office.deck.back')}
        onClick={() => actions.zOrder('back')}
        disabled={off || !anyShape}
      >
        {t('office.deck.backShort')}
      </Btn>
      <span className="cv-sep" />
      <Btn
        label={t('office.deck.bold')}
        onClick={() => actions.toggleMark('bold')}
        disabled={off || !textual}
      >
        <Icon name="bold" size={16} />
      </Btn>
      <Btn
        label={t('office.deck.italic')}
        onClick={() => actions.toggleMark('italic')}
        disabled={off || !textual}
      >
        <Icon name="italic" size={16} />
      </Btn>
      <Btn
        label={t('office.deck.smaller')}
        onClick={() => actions.bumpSize(-200)}
        disabled={off || !textual}
      >
        A-
      </Btn>
      <Btn
        label={t('office.deck.larger')}
        onClick={() => actions.bumpSize(200)}
        disabled={off || !textual}
      >
        A+
      </Btn>
      <input
        type="color"
        className="pp-color"
        aria-label={t('office.deck.fill')}
        title={t('office.deck.fill')}
        disabled={off || !fillable}
        value={colorHex(deck.theme, firstFill, '#4472C4').slice(0, 7).toLowerCase()}
        onChange={(e) => actions.setFill(e.target.value.toUpperCase())}
      />
      <span className="cv-sep" />
      <Btn label={t('office.deck.presentFromStart')} onClick={() => present(true)}>
        <Icon name="play" size={16} /> {t('office.deck.presentShort')}
      </Btn>
      <Btn label={t('office.deck.presentFromCurrent')} onClick={() => present(false)}>
        {t('office.deck.fromCurrentShort')}
      </Btn>
    </div>
  );
}
