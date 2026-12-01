import { useEffect, type ReactNode } from 'react';
import { loadCatalog, shapeOf, useCatalogs, type IconShape } from './catalog';
import { parseIconId } from './model';
import { useIcons } from './store';

/** An icon of a catalog, drawn in the current text colour. */
export function ShapeSvg({ shape, size = 16 }: { shape: IconShape; size?: number }) {
  return (
    <svg
      className="svg-icon custom-icon"
      width={size}
      height={size}
      viewBox={`0 0 ${shape.w} ${shape.h}`}
      fill="currentColor"
      aria-hidden="true"
      focusable="false"
    >
      {shape.paths.map((p, i) => (
        <path key={i} d={p.d} fillRule={p.evenOdd ? 'evenodd' : undefined} />
      ))}
    </svg>
  );
}

/**
 * The icon an id names, or `fallback` while its catalog loads, or when the id is unknown (a set or
 * a name a newer version of the app removed, a hand-edited file).
 */
export function CustomIcon({
  id,
  size = 16,
  fallback,
}: {
  id: string;
  size?: number;
  fallback: ReactNode;
}) {
  const shape = useCatalogs((s) => shapeOf(s.loaded, id));
  const set = parseIconId(id)?.set;
  useEffect(() => {
    if (set && !shape) void loadCatalog(set).catch(() => undefined);
  }, [set, shape]);
  return shape ? <ShapeSvg shape={shape} size={size} /> : <>{fallback}</>;
}

/** The custom icon of a path, if it has one, else `fallback`. */
export function PathIcon({
  path,
  size = 16,
  fallback,
}: {
  path: string;
  size?: number;
  fallback: ReactNode;
}) {
  const id = useIcons((s) => (Object.hasOwn(s.map, path) ? s.map[path] : undefined));
  return id ? <CustomIcon id={id} size={size} fallback={fallback} /> : <>{fallback}</>;
}
