// The toolbar of the deck editor: undo, slides, insert, text format, arrange, view, present. Every button
// is an action on the tab's store (actions.ts); the ones that edit are off in a read-only presentation. The
// text format groups are the shared ones (office/ui/TextFormatBar); the table bar is a second toolbar that
// shows while a table is selected.
import { lazy, Suspense, useRef, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useStore } from 'zustand';
import { Icon } from '../shell/icons';
import {
  ColorInput,
  OfficeToolbar,
  ToolButton,
  ToolGroup,
  ToolPopover,
  ToolSelect,
  ToolSeparator,
  usePopoverClose,
} from '../office/ui/OfficeToolbar';
import { swatchesOf, ThemeColorButton } from '../office/ui/ThemeColors';
import { dialog } from '../ui/dialogs';
import type { DeckActions } from './actions';
import type { AlignMode } from './arrange';
import { FormatGroups } from './FormatRow';
import { colorHex } from './model';
import { ShapeGallery } from './ShapeGallery';
import type { DeckStore } from './store';
import type { MediaKind } from './mediaOps';
import { TableBar } from './TableBar';

/**
 * A button of the deck toolbar: its own class. A press takes the focus as before, so the speaker notes
 * being typed are committed (their change event) before the action runs.
 */
export function Btn({
  label,
  onClick,
  disabled,
  pressed,
  testId,
  children,
}: {
  label: string;
  onClick: () => void;
  disabled?: boolean;
  pressed?: boolean;
  testId?: string;
  children: ReactNode;
}) {
  return (
    <ToolButton
      className="pp-tool"
      keepSelection={false}
      label={label}
      onClick={onClick}
      {...(disabled !== undefined ? { disabled } : {})}
      {...(pressed !== undefined ? { pressed } : {})}
      {...(testId ? { testId } : {})}
    >
      {children}
    </ToolButton>
  );
}

/** The gallery of the chart kinds (with the drawing of the charts) is loaded when its popover opens. */
const ChartGallery = lazy(() => import('./ChartGallery'));

const ALIGNS: { mode: AlignMode; key: string }[] = [
  { mode: 'left', key: 'left' },
  { mode: 'center', key: 'center' },
  { mode: 'right', key: 'right' },
  { mode: 'top', key: 'top' },
  { mode: 'middle', key: 'middle' },
  { mode: 'bottom', key: 'bottom' },
];

function ArrangePanel({
  actions,
  count,
  groupable,
  ungroupable,
}: {
  actions: DeckActions;
  count: number;
  groupable: boolean;
  ungroupable: boolean;
}) {
  const { t } = useTranslation();
  const close = usePopoverClose();
  const run = (fn: () => void) => (): void => {
    fn();
    close();
  };
  // one shape aligns to the slide; several to their common box, or to the slide when asked
  return (
    <div
      className="pp-arrange"
      role="menu"
      aria-label={t('office.deck.arrange')}
      data-testid="deck-arrange-panel"
    >
      <h4>{t('office.deck.align')}</h4>
      <div className="pp-arrange-grid">
        {ALIGNS.map(({ mode, key }) => (
          <button key={mode} type="button" role="menuitem" onClick={run(() => actions.align(mode))}>
            {t(`office.deck.align_${key}`)}
          </button>
        ))}
        <button
          type="button"
          role="menuitem"
          disabled={count < 2}
          onClick={run(() => actions.align('center', true))}
        >
          {t('office.deck.align_slideCenter')}
        </button>
      </div>
      <h4>{t('office.deck.distribute')}</h4>
      <div className="pp-arrange-grid">
        <button
          type="button"
          role="menuitem"
          disabled={count < 3}
          onClick={run(() => actions.distribute('horizontal'))}
        >
          {t('office.deck.distributeH')}
        </button>
        <button
          type="button"
          role="menuitem"
          disabled={count < 3}
          onClick={run(() => actions.distribute('vertical'))}
        >
          {t('office.deck.distributeV')}
        </button>
      </div>
      <h4>{t('office.deck.group')}</h4>
      <div className="pp-arrange-grid">
        <button
          type="button"
          role="menuitem"
          disabled={!groupable}
          onClick={run(() => actions.group())}
        >
          {t('office.deck.groupShapes')}
        </button>
        <button
          type="button"
          role="menuitem"
          disabled={!ungroupable}
          onClick={run(() => actions.ungroup())}
        >
          {t('office.deck.ungroupShapes')}
        </button>
        <button
          type="button"
          role="menuitem"
          disabled={count < 1}
          onClick={run(() => actions.flip('h'))}
        >
          {t('office.deck.flipH')}
        </button>
        <button
          type="button"
          role="menuitem"
          disabled={count < 1}
          onClick={run(() => actions.flip('v'))}
        >
          {t('office.deck.flipV')}
        </button>
      </div>
    </div>
  );
}

export function Toolbar({
  ds,
  actions,
  readOnly,
  present,
  onFind,
  find,
  pickMedia,
}: {
  ds: DeckStore;
  actions: DeckActions;
  readOnly: boolean;
  present: (fromStart: boolean) => void;
  /** Shows the search bar. */
  onFind: () => void;
  /** The search bar is open (the button is pressed). */
  find: boolean;
  /** Opens the file chooser of a video or a sound to embed. */
  pickMedia: (kind: MediaKind) => void;
}) {
  const { t } = useTranslation();
  const deck = useStore(ds.store, (s) => s.deck);
  const slideId = useStore(ds.store, (s) => s.slideId);
  const selection = useStore(ds.store, (s) => s.selection);
  const canUndo = useStore(ds.store, (s) => s.canUndo);
  const canRedo = useStore(ds.store, (s) => s.canRedo);
  const pane = useStore(ds.store, (s) => s.pane);
  const view = useStore(ds.store, (s) => s.view);
  const picture = useRef<HTMLInputElement>(null);
  const slide = deck.slides.find((s) => s.id === slideId);
  const picked = slide?.shapes.filter((s) => selection.includes(s.id)) ?? [];
  const anyShape = picked.length > 0;
  const fillable = picked.some((s) => s.kind === 'shape' || s.kind === 'textbox');
  const firstFill = picked.find((s) => s.fill?.type === 'solid')?.fill?.color;
  const layouts = deck.masters.flatMap((m) => m.layouts);
  const off = readOnly;
  const roots = (slide?.comments ?? []).filter((c) => c.parentId === undefined).length;

  return (
    <>
      <OfficeToolbar className="cv-toolbar pp-toolbar" label={t('office.deck.tools')}>
        <Btn
          label={t('office.deck.undo')}
          onClick={() => actions.undo()}
          disabled={off || !canUndo}
        >
          <Icon name="undo" />
        </Btn>
        <Btn
          label={t('office.deck.redo')}
          onClick={() => actions.redo()}
          disabled={off || !canRedo}
        >
          <Icon name="redo" />
        </Btn>
        <ToolSeparator className="cv-sep" />
        <Btn label={t('office.deck.newSlide')} onClick={() => actions.addSlide()} disabled={off}>
          <Icon name="plus" size={16} /> {t('office.deck.newSlideShort')}
        </Btn>
        <ToolSelect
          label={t('office.deck.layout')}
          disabled={off}
          value=""
          onChange={(v) => {
            if (v) actions.addSlide(v);
          }}
        >
          <option value="">{t('office.deck.newFromLayout')}</option>
          {layouts.map((l) => (
            <option key={l.id} value={l.id}>
              {l.name ?? l.id}
            </option>
          ))}
        </ToolSelect>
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
        <Btn
          label={t('office.deck.hideSlide')}
          pressed={!!slide?.hidden}
          onClick={() => actions.toggleHidden()}
          disabled={off}
        >
          {t('office.deck.hideShort')}
        </Btn>
        <ToolSeparator className="cv-sep" />
        <Btn label={t('office.deck.addText')} onClick={() => actions.addTextbox()} disabled={off}>
          {t('office.deck.textShort')}
        </Btn>
        <ShapeGallery disabled={off} onPick={(g) => actions.addShape(g)} />
        <Btn label={t('office.deck.addTable')} onClick={() => actions.addTable()} disabled={off}>
          {t('office.deck.tableShort')}
        </Btn>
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
        <Btn
          label={t('office.deck.addVideo')}
          onClick={() => pickMedia('video')}
          disabled={off}
          testId="deck-video-button"
        >
          {t('office.deck.videoShort')}
        </Btn>
        <Btn
          label={t('office.deck.addAudio')}
          onClick={() => pickMedia('audio')}
          disabled={off}
          testId="deck-audio-button"
        >
          {t('office.deck.audioShort')}
        </Btn>
        <ToolPopover
          label={t('office.deck.chart.insert')}
          disabled={off}
          className="pp-tool"
          testId="deck-chart-button"
          button={<>{t('office.deck.chart.short')}</>}
          panel={
            <Suspense fallback={<p className="pp-hint">{t('office.loading')}</p>}>
              <ChartGallery theme={deck.theme} onPick={(k) => actions.addChart(k)} />
            </Suspense>
          }
        />
        <ToolSeparator className="cv-sep" />
        <FormatGroups ds={ds} actions={actions} readOnly={off} />
        <ToolSeparator className="cv-sep" />
        <ColorInput
          className="pp-color"
          label={t('office.deck.fill')}
          disabled={off || !fillable}
          value={colorHex(deck.theme, firstFill, '#4472C4').slice(0, 7).toLowerCase()}
          onCommit={(hex) => actions.setFill(hex.toUpperCase())}
        />
        <ThemeColorButton
          label={`${t('office.deck.fill')}: ${t('office.format.themeColors')}`}
          swatches={swatchesOf(deck.theme.colors)}
          selected={picked.find((s) => s.fill?.type === 'solid')?.fill?.color?.scheme}
          value={colorHex(deck.theme, firstFill, '#4472C4').slice(0, 7).toLowerCase()}
          disabled={off || !fillable}
          onPick={(key) =>
            actions.setFill({
              type: 'solid',
              color: { scheme: key, hex: deck.theme.colors?.[key] ?? '#4472C4' },
            })
          }
        />
        <ToolGroup label={t('office.deck.order')}>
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
          <ToolPopover
            label={t('office.deck.arrange')}
            disabled={off || !anyShape}
            className="pp-tool"
            testId="deck-arrange-button"
            button={<>{t('office.deck.arrangeShort')}</>}
            panel={
              <ArrangePanel
                actions={actions}
                count={picked.length}
                groupable={
                  picked.length >= 2 && picked.every((s) => s.kind !== 'placeholder' && !!s.xfrm)
                }
                ungroupable={picked.some((s) => s.kind === 'group')}
              />
            }
          />
        </ToolGroup>
        <ToolSeparator className="cv-sep" />
        <Btn
          label={t('office.deck.formatPane')}
          pressed={pane === 'format'}
          onClick={() => ds.setPane(pane === 'format' ? 'none' : 'format')}
          testId="deck-format-pane-button"
        >
          {t('office.deck.formatShort')}
        </Btn>
        <Btn
          label={t('office.deck.selectionPane')}
          pressed={pane === 'selection'}
          onClick={() => ds.setPane(pane === 'selection' ? 'none' : 'selection')}
        >
          {t('office.deck.selectionShort')}
        </Btn>
        <Btn
          label={t('office.deck.comments')}
          pressed={pane === 'comments'}
          onClick={() => ds.setPane(pane === 'comments' ? 'none' : 'comments')}
          testId="deck-comments-button"
        >
          {t('office.deck.commentsShort')}
          {roots > 0 ? ` ${roots}` : ''}
        </Btn>
        <Btn
          label={t('office.deck.design.label')}
          pressed={pane === 'design'}
          onClick={() => ds.setPane(pane === 'design' ? 'none' : 'design')}
          testId="deck-design-button"
        >
          {t('office.deck.design.short')}
        </Btn>
        <Btn
          label={t('office.deck.sequenceView')}
          pressed={view === 'sorter'}
          onClick={() => ds.setView(view === 'sorter' ? 'normal' : 'sorter')}
          testId="deck-sorter-button"
        >
          {t('office.deck.sequenceShort')}
        </Btn>
        <Btn
          label={t('office.deck.master.view')}
          pressed={false}
          onClick={() => ds.setView('master')}
          testId="deck-master-button"
        >
          {t('office.deck.master.short')}
        </Btn>
        <Btn label={t('office.find.label')} pressed={find} onClick={onFind}>
          {t('office.deck.findShort')}
        </Btn>
        <ToolSeparator className="cv-sep" />
        <Btn label={t('office.deck.presentFromStart')} onClick={() => present(true)}>
          <Icon name="play" size={16} /> {t('office.deck.presentShort')}
        </Btn>
        <Btn label={t('office.deck.presentFromCurrent')} onClick={() => present(false)}>
          {t('office.deck.fromCurrentShort')}
        </Btn>
      </OfficeToolbar>
      <TableBar ds={ds} actions={actions} readOnly={off} />
    </>
  );
}
