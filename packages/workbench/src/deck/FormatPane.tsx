// The format pane (ADR-0080): the right-hand pane that edits what is selected: fill (none, solid with
// opacity, linear or radial gradient with its stops), outline (color, opacity, width, dash, ends and
// arrows), size, position, rotation and flips, and for a picture the crop and "Change picture". With no
// shape selected it edits the slide: its background, its layout, hiding it, and shows its transition.
import { lazy, Suspense } from 'react';
import { useTranslation } from 'react-i18next';
import { useStore } from 'zustand';
import { ColorInput } from '../office/ui/OfficeToolbar';
import { swatchesOf, ThemeColorButton } from '../office/ui/ThemeColors';
import type { DeckActions } from './actions';
import { alphaOf, withAlpha } from './fill';
import { FillEditor } from './FillEditor';
import { isChart } from './chartOps';
import { LayoutGallery } from './LayoutGallery';
import type { MediaCache } from './media';
import { MediaPlayer } from './MediaPlayer';
import { isMedia, mmss, trimWindow } from './mediaOps';
import {
  isLineGeom,
  ROT_UNIT,
  colorHex,
  takesText,
  xfrmOf,
  type Fill,
  type Shape,
  type Spacing,
} from './model';
import { NumField } from './NumField';
import { spacingLabel } from './text';
import type { DeckStore } from './store';

/** The chart section (its grid of data, its gallery) is a chunk of its own, loaded with the first chart selected. */
const ChartSection = lazy(() => import('./ChartPane'));

const EMU_CM = 360000;
const EMU_PT = 12700;

const DASHES = ['solid', 'dash', 'sysDash', 'dot', 'sysDot', 'dashDot', 'lgDash', 'lgDashDot'];
const ENDS = ['none', 'triangle', 'stealth', 'diamond', 'oval', 'arrow'];
const SIZES = ['sm', 'med', 'lg'];

const painted = (s: Shape): boolean => s.kind === 'shape' || s.kind === 'textbox';

/** Whether a shape is a stroke with ends (a line, a connector, an arc): arrows apply to it. */
const open = (s: Shape): boolean => isLineGeom(s.geom) || s.geom === 'arc';

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="pp-section">
      <h3>{title}</h3>
      {children}
    </section>
  );
}

/**
 * A paragraph spacing as the pane edits it: inherited, a multiple of the line (the line spacing only) or
 * points, with the number for the last two.
 */
function SpacingField({
  label,
  value,
  multiple = false,
  inherited,
  disabled,
  onChange,
}: {
  label: string;
  value: Spacing | undefined;
  /** What the level gives the paragraph, shown beside "inherited". */
  inherited?: Spacing | undefined;
  multiple?: boolean;
  disabled: boolean;
  onChange: (v: Spacing | null) => void;
}) {
  const { t } = useTranslation();
  const kind = value?.pts !== undefined ? 'pts' : value?.pct !== undefined ? 'pct' : 'none';
  const set = (k: string): void => {
    if (k === 'none') onChange(null);
    else if (k === 'pct') onChange({ pct: multiple ? 100000 : 0 });
    else onChange({ pts: value?.pts ?? 0 });
  };
  return (
    <div className="pp-row pp-spacing">
      <span>{label}</span>
      <select
        aria-label={label}
        value={kind}
        disabled={disabled}
        onChange={(e) => set(e.target.value)}
      >
        <option value="none">
          {inherited
            ? t('office.deck.pane.spacingInheritedValue', {
                value: spacingLabel(inherited, multiple),
              })
            : t('office.deck.pane.spacingInherited')}
        </option>
        <option value="pct">
          {multiple ? t('office.deck.pane.spacingMultiple') : t('office.deck.pane.spacingPercent')}
        </option>
        <option value="pts">{t('office.deck.pane.spacingPoints')}</option>
      </select>
      {kind === 'pct' && (
        <NumField
          label={label}
          suffix={multiple ? '×' : '%'}
          value={(value?.pct ?? 0) / (multiple ? 100000 : 1000)}
          min={0}
          max={multiple ? 10 : 1000}
          step={multiple ? 0.05 : 5}
          disabled={disabled}
          onCommit={(v) => onChange({ pct: Math.round(v * (multiple ? 100000 : 1000)) })}
        />
      )}
      {kind === 'pts' && (
        <NumField
          label={label}
          suffix="pt"
          value={(value?.pts ?? 0) / 100}
          min={0}
          max={1584}
          step={0.5}
          disabled={disabled}
          onCommit={(v) => onChange({ pts: Math.round(v * 100) })}
        />
      )}
    </div>
  );
}

export function FormatPane({
  ds,
  actions,
  readOnly,
  pickPicture,
  media,
  schema = false,
}: {
  ds: DeckStore;
  actions: DeckActions;
  readOnly: boolean;
  /** Opens the file chooser of "Change picture". */
  pickPicture: () => void;
  /** Where a selected video or sound is read from, to try it from the pane. */
  media?: MediaCache;
  /** The schema view: with nothing selected the pane edits the master's or layout's background only. */
  schema?: boolean;
}) {
  const { t } = useTranslation();
  const deck = useStore(ds.store, (s) => s.deck);
  const slideId = useStore(ds.store, (s) => s.slideId);
  const selection = useStore(ds.store, (s) => s.selection);
  const cropping = useStore(ds.store, (s) => s.cropping);
  const swatches = swatchesOf(deck.theme.colors);
  const slide = deck.slides.find((s) => s.id === slideId);
  const picked = slide?.shapes.filter((s) => selection.includes(s.id)) ?? [];
  const first = picked[0];
  const fillable = picked.filter(painted);
  const pics = picked.filter((s) => s.kind === 'picture' && s.picture);
  const clips = picked.filter(isMedia);
  const charts = picked.filter(isChart);
  const only = picked.length === 1 ? first : undefined;
  const frame = only ? xfrmOf(only) : undefined;
  const off = readOnly;

  const title = (
    <h2 className="pp-pane-title">
      {picked.length === 0
        ? t('office.deck.pane.slideTitle')
        : picked.length === 1
          ? t('office.deck.pane.shapeTitle')
          : t('office.deck.pane.shapesTitle', { count: picked.length })}
    </h2>
  );

  if (!slide) return <div className="pp-pane" />;

  if (picked.length === 0) {
    const tr = slide.info?.transition;
    return (
      <div
        className="pp-pane"
        role="region"
        aria-label={t('office.deck.pane.label')}
        data-testid="deck-format-pane"
      >
        {title}
        <Section title={t('office.deck.pane.background')}>
          <FillEditor
            label={t('office.deck.pane.background')}
            theme={deck.theme}
            fill={slide.background}
            disabled={off}
            allowInherit
            onChange={(f) => actions.setBackground(f)}
            onLive={(f) => actions.setBackground(f)}
            onInherit={() => actions.setBackground(null)}
          />
        </Section>
        {!schema && (
          <Section title={t('office.deck.pane.layout')}>
            <LayoutGallery
              deck={deck}
              current={slide.layoutId}
              disabled={off}
              onPick={(id) => actions.changeLayout(id)}
            />
            <button type="button" disabled={off} onClick={() => actions.resetSlide()}>
              {t('office.deck.pane.reset')}
            </button>
          </Section>
        )}
        {!schema && (
          <Section title={t('office.deck.pane.slide')}>
            <label className="pp-row">
              <input
                type="checkbox"
                checked={!!slide.hidden}
                disabled={off}
                onChange={() => actions.toggleHidden()}
              />
              <span>{t('office.deck.pane.hidden')}</span>
            </label>
            <p className="pp-hint">
              {tr
                ? t('office.deck.pane.transition', {
                    type: t(`office.deck.transition.${tr.type}`, {
                      defaultValue: tr.effect ?? tr.type,
                    }),
                    seconds: Math.round(tr.durationMs / 100) / 10,
                  })
                : t('office.deck.pane.noTransition')}
              {tr?.advanceAfterMs !== undefined &&
                ' ' +
                  t('office.deck.pane.advanceAfter', {
                    seconds: Math.round(tr.advanceAfterMs / 100) / 10,
                  })}
              {(slide.info?.builds?.length ?? 0) > 0 &&
                ' ' + t('office.deck.pane.builds', { count: slide.info?.builds?.length ?? 0 })}
            </p>
          </Section>
        )}
      </div>
    );
  }

  const fill: Fill | undefined = fillable[0]?.fill;
  const line = fillable[0]?.line ?? picked.find((s) => open(s))?.line;
  const strokeable = picked.filter((s) => painted(s));
  const lineNone = line?.none === true;
  const lineColor = line?.color;
  const arrows = picked.some(open);
  const textual = picked.some((s) => takesText(s) && s.text);
  const para = actions.textState();

  return (
    <div
      className="pp-pane"
      role="region"
      aria-label={t('office.deck.pane.label')}
      data-testid="deck-format-pane"
    >
      {title}
      {fillable.length > 0 && !isLineGeom(fillable[0]?.geom) && (
        <Section title={t('office.deck.pane.fill')}>
          <FillEditor
            label={t('office.deck.pane.fill')}
            theme={deck.theme}
            fill={fill}
            disabled={off}
            onChange={(f) => actions.setFill(f)}
            onLive={(f, key) => actions.setFillLive(f, key)}
          />
        </Section>
      )}
      {strokeable.length > 0 && (
        <Section title={t('office.deck.pane.line')}>
          <label className="pp-row">
            <span>{t('office.deck.pane.lineKind')}</span>
            <select
              aria-label={t('office.deck.pane.lineKind')}
              value={lineNone ? 'none' : 'solid'}
              disabled={off}
              onChange={(e) =>
                actions.setLine(
                  e.target.value === 'none'
                    ? { none: true }
                    : { none: null, ...(line?.width ? {} : { width: 12700 }) },
                )
              }
            >
              <option value="none">{t('office.deck.pane.fillNone')}</option>
              <option value="solid">{t('office.deck.pane.fillSolid')}</option>
            </select>
          </label>
          {!lineNone && (
            <>
              <div className="pp-row">
                <span>{t('office.deck.pane.color')}</span>
                <ColorInput
                  label={`${t('office.deck.pane.line')}: ${t('office.deck.pane.color')}`}
                  value={colorHex(deck.theme, lineColor, '#000000').slice(0, 7).toLowerCase()}
                  disabled={off}
                  onCommit={(hex) =>
                    actions.setLine({
                      color: withAlpha({ hex: hex.toUpperCase() }, alphaOf(lineColor)),
                    })
                  }
                />
                <ThemeColorButton
                  label={`${t('office.deck.pane.line')}: ${t('office.format.themeColors')}`}
                  swatches={swatches}
                  selected={lineColor?.scheme}
                  value={colorHex(deck.theme, lineColor, '#000000').slice(0, 7).toLowerCase()}
                  disabled={off}
                  onPick={(key) =>
                    actions.setLine({
                      color: withAlpha(
                        { scheme: key, hex: deck.theme.colors?.[key] ?? '#000000' },
                        alphaOf(lineColor),
                      ),
                    })
                  }
                />
              </div>
              <label className="pp-row">
                <span>{t('office.deck.pane.opacity')}</span>
                <input
                  type="range"
                  min={0}
                  max={100}
                  value={Math.round(alphaOf(lineColor) * 100)}
                  disabled={off}
                  aria-label={`${t('office.deck.pane.line')}: ${t('office.deck.pane.opacity')} (%)`}
                  onChange={(e) =>
                    actions.setLine(
                      {
                        color: withAlpha(
                          lineColor ?? { hex: '#000000' },
                          Number(e.target.value) / 100,
                        ),
                      },
                      'line-alpha',
                    )
                  }
                />
                <span className="pp-num-suffix">{Math.round(alphaOf(lineColor) * 100)}%</span>
              </label>
              <NumField
                label={t('office.deck.pane.width')}
                suffix="pt"
                value={(line?.width ?? 12700) / EMU_PT}
                min={0}
                max={100}
                step={0.25}
                disabled={off}
                onCommit={(v) => actions.setLine({ width: Math.round(v * EMU_PT) })}
              />
              <label className="pp-row">
                <span>{t('office.deck.pane.dash')}</span>
                <select
                  aria-label={t('office.deck.pane.dash')}
                  value={line?.dash ?? 'solid'}
                  disabled={off}
                  onChange={(e) =>
                    actions.setLine({ dash: e.target.value === 'solid' ? null : e.target.value })
                  }
                >
                  {DASHES.map((d) => (
                    <option key={d} value={d}>
                      {t(`office.deck.dash.${d}`)}
                    </option>
                  ))}
                </select>
              </label>
              <label className="pp-row">
                <span>{t('office.deck.pane.cap')}</span>
                <select
                  aria-label={t('office.deck.pane.cap')}
                  value={line?.cap ?? 'flat'}
                  disabled={off}
                  onChange={(e) =>
                    actions.setLine({ cap: e.target.value === 'flat' ? null : e.target.value })
                  }
                >
                  {['flat', 'rnd', 'sq'].map((c) => (
                    <option key={c} value={c}>
                      {t(`office.deck.cap.${c}`)}
                    </option>
                  ))}
                </select>
              </label>
              <label className="pp-row">
                <span>{t('office.deck.pane.join')}</span>
                <select
                  aria-label={t('office.deck.pane.join')}
                  value={line?.join ?? 'miter'}
                  disabled={off}
                  onChange={(e) =>
                    actions.setLine({ join: e.target.value === 'miter' ? null : e.target.value })
                  }
                >
                  {['round', 'bevel', 'miter'].map((c) => (
                    <option key={c} value={c}>
                      {t(`office.deck.join.${c}`)}
                    </option>
                  ))}
                </select>
              </label>
              {arrows &&
                (['head', 'tail'] as const).map((end) => (
                  <div key={end} className="pp-row pp-ends">
                    <span>{t(`office.deck.pane.${end}`)}</span>
                    <select
                      aria-label={t(`office.deck.pane.${end}`)}
                      value={line?.[end] ?? 'none'}
                      disabled={off}
                      onChange={(e) =>
                        actions.setLine({
                          [end]: e.target.value === 'none' ? null : e.target.value,
                        })
                      }
                    >
                      {ENDS.map((x) => (
                        <option key={x} value={x}>
                          {t(`office.deck.end.${x}`)}
                        </option>
                      ))}
                    </select>
                    {(['W', 'Len'] as const).map((dim) => (
                      <select
                        key={dim}
                        aria-label={t(`office.deck.pane.${end}${dim}`)}
                        title={t(`office.deck.pane.${end}${dim}`)}
                        value={line?.[`${end}${dim}` as 'headW'] ?? 'med'}
                        disabled={off || (line?.[end] ?? 'none') === 'none'}
                        onChange={(e) =>
                          actions.setLine({
                            [`${end}${dim}`]: e.target.value === 'med' ? null : e.target.value,
                          })
                        }
                      >
                        {SIZES.map((x) => (
                          <option key={x} value={x}>
                            {t(`office.deck.size.${x}`)}
                          </option>
                        ))}
                      </select>
                    ))}
                  </div>
                ))}
            </>
          )}
        </Section>
      )}
      {textual && (
        <Section title={t('office.deck.pane.paragraph')}>
          <SpacingField
            label={t('office.deck.lineSpacing')}
            value={para?.lineSpacing}
            inherited={para?.inherited.lineSpacing}
            multiple
            disabled={off}
            onChange={(v) => actions.setSpacing('lineSpacing', v)}
          />
          <SpacingField
            label={t('office.deck.spaceBefore')}
            value={para?.spaceBefore}
            inherited={para?.inherited.spaceBefore}
            disabled={off}
            onChange={(v) => actions.setSpacing('spaceBefore', v)}
          />
          <SpacingField
            label={t('office.deck.spaceAfter')}
            value={para?.spaceAfter}
            inherited={para?.inherited.spaceAfter}
            disabled={off}
            onChange={(v) => actions.setSpacing('spaceAfter', v)}
          />
        </Section>
      )}
      {only && frame && (
        <Section title={t('office.deck.pane.geometry')}>
          <div className="pp-grid">
            <NumField
              label={t('office.deck.pane.x')}
              suffix="cm"
              value={frame.x / EMU_CM}
              disabled={off}
              step={0.1}
              testId="deck-frame-x"
              onCommit={(v) => actions.setFrame({ x: v * EMU_CM })}
            />
            <NumField
              label={t('office.deck.pane.y')}
              suffix="cm"
              value={frame.y / EMU_CM}
              disabled={off}
              step={0.1}
              testId="deck-frame-y"
              onCommit={(v) => actions.setFrame({ y: v * EMU_CM })}
            />
            <NumField
              label={t('office.deck.pane.w')}
              suffix="cm"
              value={frame.cx / EMU_CM}
              min={0}
              disabled={off}
              step={0.1}
              testId="deck-frame-w"
              onCommit={(v) => actions.setFrame({ cx: v * EMU_CM })}
            />
            <NumField
              label={t('office.deck.pane.h')}
              suffix="cm"
              value={frame.cy / EMU_CM}
              min={0}
              disabled={off}
              step={0.1}
              testId="deck-frame-h"
              onCommit={(v) => actions.setFrame({ cy: v * EMU_CM })}
            />
            <NumField
              label={t('office.deck.pane.rotation')}
              suffix="°"
              value={(frame.rot ?? 0) / ROT_UNIT}
              min={0}
              max={359.99}
              disabled={off}
              testId="deck-frame-rot"
              onCommit={(v) => actions.setFrame({ rot: v * ROT_UNIT })}
            />
          </div>
          <div className="pp-row">
            <button
              type="button"
              disabled={off}
              aria-pressed={!!frame.flipH}
              onClick={() => actions.flip('h')}
            >
              {t('office.deck.pane.flipH')}
            </button>
            <button
              type="button"
              disabled={off}
              aria-pressed={!!frame.flipV}
              onClick={() => actions.flip('v')}
            >
              {t('office.deck.pane.flipV')}
            </button>
          </div>
        </Section>
      )}
      {charts.length === 1 && (
        <Section title={t('office.deck.chart.title')}>
          <Suspense fallback={<p className="pp-hint">{t('office.loading')}</p>}>
            <ChartSection
              key={`${slideId}:${charts[0]!.id}`}
              chart={charts[0]!.chart}
              actions={actions}
              disabled={off}
            />
          </Suspense>
        </Section>
      )}
      {clips.length > 0 && (
        <Section title={t('office.deck.media.title')}>
          {clips.length === 1 && media && (
            <MediaPlayer
              key={`${slideId}:${clips[0]!.id}:${clips[0]!.media.rId ?? 'new'}`}
              shape={clips[0]!}
              owner={slide.duplicateOf ?? slide.id}
              media={media}
              variant="trial"
            />
          )}
          <label className="pp-row">
            <span>{t('office.deck.media.start')}</span>
            <select
              aria-label={t('office.deck.media.start')}
              value={clips[0]!.media.playback.start === 'auto' ? 'auto' : 'click'}
              disabled={off}
              onChange={(e) => actions.setPlayback({ start: e.target.value })}
            >
              <option value="click">{t('office.deck.media.startClick')}</option>
              <option value="auto">{t('office.deck.media.startAuto')}</option>
            </select>
          </label>
          <label className="pp-row">
            <input
              type="checkbox"
              checked={!!clips[0]!.media.playback.loop}
              disabled={off}
              onChange={(e) => actions.setPlayback({ loop: e.target.checked })}
            />
            <span>{t('office.deck.media.loop')}</span>
          </label>
          <label className="pp-row">
            <span>{t('office.deck.media.volume')}</span>
            <input
              type="range"
              min={0}
              max={100}
              value={Math.round((clips[0]!.media.playback.volume ?? 50000) / 1000)}
              disabled={off}
              aria-label={t('office.deck.media.volume') + ' (%)'}
              onChange={(e) =>
                actions.setPlayback({ volume: Number(e.target.value) * 1000 }, 'volume')
              }
            />
            <span className="pp-num-suffix">
              {Math.round((clips[0]!.media.playback.volume ?? 50000) / 1000)}%
            </span>
          </label>
          <label className="pp-row">
            <input
              type="checkbox"
              checked={!!clips[0]!.media.playback.muted}
              disabled={off}
              onChange={(e) => actions.setPlayback({ muted: e.target.checked })}
            />
            <span>{t('office.deck.media.muted')}</span>
          </label>
          {clips[0]!.media.trim && (
            <p className="pp-hint">
              {t('office.deck.media.trim', {
                from: mmss(trimWindow(clips[0]!.media).start * 1000),
                to: clips[0]!.media.trim.endMs
                  ? mmss(clips[0]!.media.trim.endMs)
                  : t('office.deck.media.trimEnd'),
              })}
            </p>
          )}
        </Section>
      )}
      {pics.length > 0 && (
        <Section title={t('office.deck.pane.picture')}>
          <div className="pp-grid">
            {(['l', 't', 'r', 'b'] as const).map((side) => {
              const c = pics[0]!.picture?.crop ?? { l: 0, t: 0, r: 0, b: 0 };
              return (
                <NumField
                  key={side}
                  label={t(`office.deck.pane.crop.${side}`)}
                  suffix="%"
                  value={c[side] / 1000}
                  min={0}
                  max={99}
                  step={1}
                  disabled={off}
                  testId={`deck-crop-${side}`}
                  onCommit={(v) => actions.setCrop({ ...c, [side]: Math.round(v * 1000) })}
                />
              );
            })}
          </div>
          <div className="pp-row">
            <button type="button" disabled={off} onClick={pickPicture}>
              {t('office.deck.pane.changePicture')}
            </button>
            <button
              type="button"
              disabled={off || pics.length !== 1}
              aria-pressed={cropping}
              onClick={() => actions.toggleCropping()}
            >
              {t('office.deck.pane.cropOnSlide')}
            </button>
          </div>
        </Section>
      )}
    </div>
  );
}
