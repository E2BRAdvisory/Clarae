// The panel of HATCH (ADR-0078, M45): the gallery of the patterns of the engine (Info.hatchPatterns), each drawn on
// a canvas with the scale and the angle that are set, and the two fields. The same editor is the hatch section of
// the properties of a selected hatch. It shows and reports; the view puts the values in the memory of the tool or
// sends setHatch.
import { useTranslation } from 'react-i18next';
import { NumberField, Swatch } from './CadFields';
import { patternDraw } from './hatchPreview';

export interface HatchValues {
  pattern: string;
  scale: number;
  angle: number;
}

/** The pattern, scale and angle fields with the gallery; `onChange` gets the whole set with one thing changed. */
export function HatchEditor({
  values,
  patterns,
  disabled,
  onChange,
}: {
  values: HatchValues;
  patterns: string[];
  disabled?: boolean;
  onChange: (next: HatchValues) => void;
}) {
  const { t } = useTranslation();
  // a hatch read from a file can have a pattern the library does not: it is shown, and chosen away from
  const names = patterns.includes(values.pattern) ? patterns : [values.pattern, ...patterns];
  return (
    <div className="cad-hatch-editor" role="group" aria-label={t('office.cad.hatchEditor')}>
      <div
        className="cad-patterns"
        role="radiogroup"
        aria-label={t('office.cad.hatchPattern')}
        onKeyDown={(e) => {
          // a radio group has one tab stop and the arrows move the choice, as the role says
          const step =
            e.key === 'ArrowRight' || e.key === 'ArrowDown'
              ? 1
              : e.key === 'ArrowLeft' || e.key === 'ArrowUp'
                ? -1
                : 0;
          if (!step || disabled) return;
          e.preventDefault();
          const at = Math.max(0, names.indexOf(values.pattern));
          const next = names[(at + step + names.length) % names.length];
          if (next === undefined) return;
          onChange({ ...values, pattern: next });
          const buttons =
            e.currentTarget.querySelectorAll<HTMLButtonElement>('button[role="radio"]');
          buttons[(at + step + names.length) % names.length]?.focus();
        }}
      >
        {names.map((name) => {
          const label = t(`office.cad.pattern.${name}`, { defaultValue: name });
          const on = name === values.pattern;
          return (
            <button
              key={name}
              type="button"
              role="radio"
              aria-checked={on}
              tabIndex={on ? 0 : -1}
              className={'cad-pattern' + (on ? ' on' : '')}
              disabled={disabled}
              title={label}
              onClick={() => !on && onChange({ ...values, pattern: name })}
            >
              <Swatch
                deps={[name, values.scale, values.angle]}
                draw={(ctx, theme, size) => {
                  const d = patternDraw(name, values.scale, values.angle, size);
                  ctx.strokeStyle = theme.fg;
                  ctx.fillStyle = theme.fg;
                  ctx.lineWidth = 1;
                  if (d.solid) ctx.fillRect(0, 0, size, size);
                  ctx.beginPath();
                  for (const [x1, y1, x2, y2] of d.segments) {
                    ctx.moveTo(x1, y1);
                    ctx.lineTo(x2, y2);
                  }
                  ctx.stroke();
                  for (const [x, y] of d.dots) ctx.fillRect(x - 0.75, y - 0.75, 1.5, 1.5);
                }}
              />
              <span className="cad-pattern-name">{label}</span>
            </button>
          );
        })}
      </div>
      <label className="cad-field">
        <span>{t('office.cad.hatchScale')}</span>
        <NumberField
          value={values.scale}
          label={t('office.cad.hatchScale')}
          accept={(n) => n > 0}
          disabled={disabled || values.pattern === 'SOLID'}
          onCommit={(scale) => onChange({ ...values, scale })}
          testId="cad-hatch-scale"
        />
      </label>
      <label className="cad-field">
        <span>{t('office.cad.hatchAngle')}</span>
        <NumberField
          value={values.angle}
          label={t('office.cad.hatchAngle')}
          accept={() => true}
          disabled={disabled || values.pattern === 'SOLID'}
          onCommit={(angle) => onChange({ ...values, angle })}
          testId="cad-hatch-angle"
        />
      </label>
    </div>
  );
}

/** The panel of the tool: shown while HATCH runs, with the values the next hatches take. */
export function HatchPanel(props: {
  values: HatchValues;
  patterns: string[];
  readOnly: boolean;
  onChange: (next: HatchValues) => void;
}) {
  const { t } = useTranslation();
  return (
    <aside className="cad-panel" aria-label={t('office.cad.hatchPanel')} data-testid="cad-hatch">
      <h3>{t('office.cad.hatchPanel')}</h3>
      <HatchEditor
        values={props.values}
        patterns={props.patterns}
        disabled={props.readOnly}
        onChange={props.onChange}
      />
    </aside>
  );
}
