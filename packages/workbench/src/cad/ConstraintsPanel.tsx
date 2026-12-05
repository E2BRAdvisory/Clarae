// The constraints of the drawing (ADR-0085): the list (type, what it ties, the value of a dimension, the state),
// the degrees of freedom the groups leave, the conflicts, deletion, and the switch that shows or hides the signs
// on the drawing. The engine owns the answers: this only shows them and calls back for every change.
import { useTranslation } from 'react-i18next';
import type { CadModel } from '../app/api';
import { NumberField } from './CadFields';
import type { ConstraintToolName } from './toolsConstraint';
import { DIMENSIONAL, refsLabel, statusCounts, totalDof, type ConstraintInfo } from './constraints';

interface Props {
  result: CadModel.ConstraintsResult | null;
  readOnly: boolean;
  /** The constraint picked in the list (its entities are selected on the drawing). */
  picked: string;
  showMarks: boolean;
  /** The last refusal of a change (translated). */
  error: string;
  onPick: (id: string) => void;
  onDelete: (id: string) => void;
  onValue: (id: string, value: number) => void;
  onToggleMarks: () => void;
  /** The tool running, and how to start one (the buttons of the two groups). */
  activeTool: string;
  onTool: (tool: ConstraintToolName) => void;
}

/** The tools of the panel in two groups, with the command that starts each one at the line. */
const GROUPS: {
  key: 'geometric' | 'dimensional';
  tools: { tool: ConstraintToolName; alias: string }[];
}[] = [
  {
    key: 'geometric',
    tools: [
      { tool: 'conCoincident', alias: 'GCCOINCIDENT' },
      { tool: 'conConcentric', alias: 'GCCONCENTRIC' },
      { tool: 'conHorizontal', alias: 'GCHORIZONTAL' },
      { tool: 'conVertical', alias: 'GCVERTICAL' },
      { tool: 'conParallel', alias: 'GCPARALLEL' },
      { tool: 'conPerpendicular', alias: 'GCPERPENDICULAR' },
      { tool: 'conTangent', alias: 'GCTANGENT' },
      { tool: 'conEqual', alias: 'GCEQUAL' },
      { tool: 'conFix', alias: 'GCFIX' },
    ],
  },
  {
    key: 'dimensional',
    tools: [
      { tool: 'conDistance', alias: 'DCLINEAR' },
      { tool: 'conRadius', alias: 'DCRADIUS' },
      { tool: 'conAngle', alias: 'DCANGULAR' },
    ],
  },
];

const valueOk =
  (c: ConstraintInfo) =>
  (n: number): boolean =>
    c.type === 'angle' ? Number.isFinite(n) : n > 0 && Number.isFinite(n);

export function ConstraintsPanel(p: Props) {
  const { t } = useTranslation();
  const list = p.result?.constraints ?? [];
  const comps = p.result?.components ?? [];
  const counts = statusCounts(comps);
  const dof = totalDof(comps);
  const deleteLabel = (c: ConstraintInfo): string =>
    t('office.cad.constraints.delete', {
      name: `${t(`office.cad.constraints.type.${c.type}`, { defaultValue: c.type })} ${refsLabel(c)}`,
    });
  const bad = comps.filter(
    (c) => c.status === 'over' || c.status === 'conflict' || c.status === 'unsolved',
  );
  return (
    <aside
      className="cad-panel"
      aria-label={t('office.cad.constraints.title')}
      data-testid="cad-constraints"
    >
      <h3>{t('office.cad.constraints.title')}</h3>
      {GROUPS.map((g) => (
        <div
          key={g.key}
          className="cad-con-tools"
          role="group"
          aria-label={t(`office.cad.constraints.group.${g.key}`)}
        >
          {g.tools.map(({ tool, alias }) => (
            <button
              key={tool}
              className={'cad-tool' + (p.activeTool === tool ? ' active' : '')}
              aria-pressed={p.activeTool === tool}
              disabled={p.readOnly}
              title={`${t(`office.cad.tool.${tool}`)} (${alias})`}
              onClick={() => p.onTool(tool)}
            >
              {t(`office.cad.tool.${tool}`)}
            </button>
          ))}
        </div>
      ))}
      <label className="cad-check">
        <input type="checkbox" checked={p.showMarks} onChange={p.onToggleMarks} />
        <span>{t('office.cad.constraints.showMarks')}</span>
      </label>
      {list.length > 0 && (
        <p className="cad-hint muted" role="status" data-testid="cad-constraints-summary">
          {t('office.cad.constraints.summary', { count: list.length, dof })}
          {Object.entries(counts)
            .map(
              ([k, n]) =>
                ' · ' + t(`office.cad.constraints.status.${k}`, { defaultValue: k }) + ' ' + n,
            )
            .join('')}
        </p>
      )}
      {bad.length > 0 && (
        <p className="cad-locked-note" role="alert">
          {t('office.cad.constraints.problem', { count: bad.length })}
        </p>
      )}
      {p.error && (
        <p className="cad-locked-note" role="alert">
          {p.error}
        </p>
      )}
      {list.length === 0 ? (
        <p className="cad-hint muted">{t('office.cad.constraints.none')}</p>
      ) : (
        <ul className="cad-constraints">
          {list.map((c) => (
            <li key={c.id} className={c.id === p.picked ? 'picked' : ''}>
              <button
                className="cad-layer-name"
                aria-pressed={c.id === p.picked}
                title={refsLabel(c)}
                onClick={() => p.onPick(c.id === p.picked ? '' : c.id)}
              >
                {t(`office.cad.constraints.type.${c.type}`, { defaultValue: c.type })}
                {c.reference ? ' (' + t('office.cad.constraints.reference') + ')' : ''}
                <span className="cad-con-refs muted"> {refsLabel(c)}</span>
              </button>
              {DIMENSIONAL.has(c.type) && c.value !== undefined && (
                <NumberField
                  value={c.value}
                  label={t('office.cad.constraints.value', {
                    type: t(`office.cad.constraints.type.${c.type}`, { defaultValue: c.type }),
                  })}
                  accept={valueOk(c)}
                  disabled={p.readOnly || !!c.reference}
                  onCommit={(n) => p.onValue(c.id, n)}
                />
              )}
              <span
                className={'cad-con-state ' + c.state}
                title={c.reason ?? ''}
                data-state={c.state}
              >
                {t(`office.cad.constraints.state.${c.state}`, { defaultValue: c.state })}
              </span>
              <button
                className="cad-small-btn danger"
                disabled={p.readOnly}
                aria-label={deleteLabel(c)}
                title={deleteLabel(c)}
                onClick={() => p.onDelete(c.id)}
              >
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
    </aside>
  );
}
