// The help on the arguments while a formula is typed (ADR-0080): the signature of the function the caret
// is in, with the argument being typed in bold, and a short description for the main functions. It sits
// under the formula bar, and the inputs name it with aria-describedby, so a screen reader reads it.
import { useTranslation } from 'react-i18next';
import { callAt, helpFor, type FuncInfo } from './signature';

export const FORMULA_HELP_ID = 'sheet-formula-help';

export function FormulaHelp({
  text,
  caret,
  lang,
  functions,
}: {
  /** What is being typed (a formula starts with "="). */
  text: string;
  caret: number;
  lang: 'it' | 'en';
  functions: ReadonlyMap<string, FuncInfo> | null;
}) {
  const { t } = useTranslation();
  const sep = lang === 'it' ? ';' : ',';
  const call = functions ? callAt(text, caret, sep) : null;
  const info = call ? functions?.get(call.name) : undefined;
  if (!call || !info) return null;
  const help = helpFor(info, call.arg);
  const about = t(`office.sheet.fn.${info.name}`, { defaultValue: '' });
  return (
    <div
      id={FORMULA_HELP_ID}
      className="sheet-fn-help"
      role="tooltip"
      data-testid="sheet-formula-help"
    >
      <span className="sheet-fn-signature">
        {help.name}(
        {help.parts.map((p, i) => (
          <span key={i}>
            {i > 0 && sep + ' '}
            {p.active ? (
              <strong className="sheet-fn-arg active">
                {p.optional ? '[' + p.text + ']' : p.text}
              </strong>
            ) : (
              <span className="sheet-fn-arg">{p.optional ? '[' + p.text + ']' : p.text}</span>
            )}
          </span>
        ))}
        {help.variadic && sep + ' …'})
      </span>
      {about !== '' && <span className="sheet-fn-about">{about}</span>}
    </div>
  );
}
