// The glyphs of the drawing editor's toolbar and layer panel (ADR-0088): the Material "Two tone" set the
// rest of the application uses (D-01) has no icon for most drafting tools (fillet, trim, spline, the
// dimensions…), so these are drawn here in the same 24×24 grid and the same two tones. They load with the
// lazy CAD chunk. Each mark is a path and how it is painted:
//   s  the main stroke          g  the secondary stroke (existing geometry)    gd  the same, dashed
//   f  a solid fill (grips)     t  the secondary area, the 0.3 tone of the Two tone set
// Everything is drawn with currentColor and no style attribute (the CSP forbids one in markup).

export type CadMark = readonly [kind: 's' | 'g' | 'gd' | 'f' | 't', d: string];

export const CAD_ICONS = {
  line: [
    ['s', 'M5 19 19 5'],
    ['f', 'M3.4 17.4h3.2v3.2h-3.2z'],
    ['f', 'M17.4 3.4h3.2v3.2h-3.2z'],
  ],
  pline: [
    ['s', 'M3 19 8 8l6 7 7-10'],
    ['f', 'M1.4 17.4h3.2v3.2h-3.2z'],
    ['f', 'M6.4 6.4h3.2v3.2h-3.2z'],
    ['f', 'M12.4 13.4h3.2v3.2h-3.2z'],
    ['f', 'M19.4 3.4h3.2v3.2h-3.2z'],
  ],
  circle: [
    ['t', 'M4 12a8 8 0 1 0 16 0a8 8 0 1 0 -16 0z'],
    ['s', 'M4 12a8 8 0 1 0 16 0a8 8 0 1 0 -16 0z'],
    ['f', 'M10.6 12a1.4 1.4 0 1 0 2.8 0a1.4 1.4 0 1 0 -2.8 0z'],
  ],
  arc: [
    ['s', 'M4 17A9 9 0 0 1 20 17'],
    ['f', 'M2.4 15.4h3.2v3.2h-3.2z'],
    ['f', 'M18.4 15.4h3.2v3.2h-3.2z'],
    ['f', 'M10.4 10.5h3.2v3.2h-3.2z'],
  ],
  rect: [
    ['t', 'M4 6h16v12H4z'],
    ['s', 'M4 6h16v12H4z'],
  ],
  ellipse: [
    ['t', 'M3 12a9 6 0 1 0 18 0a9 6 0 1 0-18 0z'],
    ['s', 'M3 12a9 6 0 1 0 18 0a9 6 0 1 0-18 0z'],
  ],
  polygon: [
    ['t', 'M20 12 16 18.93 8 18.93 4 12 8 5.07 16 5.07z'],
    ['s', 'M20 12 16 18.93 8 18.93 4 12 8 5.07 16 5.07z'],
  ],
  spline: [
    ['gd', 'M3 16 7 4l9 16 5-12'],
    ['s', 'M3 16C6 4 10 4 12 12s6 8 9-4'],
    ['f', 'M1.4 14.4h3.2v3.2h-3.2z'],
    ['f', 'M19.4 6.4h3.2v3.2h-3.2z'],
  ],
  point: [
    ['g', 'M12 3v5M12 16v5M3 12h5M16 12h5'],
    ['f', 'M9.4 12a2.6 2.6 0 1 0 5.2 0a2.6 2.6 0 1 0 -5.2 0z'],
  ],
  xline: [
    ['s', 'M2 12h20M5 9l-3 3 3 3M19 9l3 3-3 3'],
    ['f', 'M10.4 10.4h3.2v3.2h-3.2z'],
  ],
  ray: [
    ['s', 'M6 12h16M19 9l3 3-3 3'],
    ['f', 'M2.8 12a2.2 2.2 0 1 0 4.4 0a2.2 2.2 0 1 0 -4.4 0z'],
  ],
  text: [['s', 'M6 20 12 4l6 16M8.3 14h7.4']],
  mtext: [['s', 'M3 13 7 4l4 9M4.6 10h4.8M14 6h7M14 10h7M3 16h18M3 20h13']],
  hatch: [
    ['t', 'M4 4h16v16H4z'],
    ['s', 'M4 4h16v16H4z'],
    ['s', 'M4 12l8-8M4 20 20 4M12 20l8-8'],
  ],
  dimlinear: [
    ['t', 'M5 14h14v6H5z'],
    ['g', 'M5 20V7M19 20V7'],
    ['s', 'M5 10h14'],
    ['f', 'M5 10l3.5-2v4z'],
    ['f', 'M19 10l-3.5-2v4z'],
  ],
  dimaligned: [
    ['g', 'M8 20 20 8'],
    ['g', 'M8 20 3.8 15.8M20 8l-4.2-4.2'],
    ['s', 'M4.5 16.5 16.5 4.5'],
    ['f', 'M4.5 16.5 7.75 15.51 5.49 13.25z'],
    ['f', 'M16.5 4.5 15.51 7.75 13.25 5.49z'],
  ],
  dimangular: [
    ['g', 'M4 20h17M4 20 16 8'],
    ['s', 'M15 20A11 11 0 0 0 11.78 12.22'],
    ['f', 'M15 20 13.4 16.8h3.2z'],
    ['f', 'M11.78 12.22 15.03 13.21 12.77 15.47z'],
  ],
  dimradius: [
    ['t', 'M3 14a7 7 0 1 0 14 0a7 7 0 1 0 -14 0z'],
    ['g', 'M3 14a7 7 0 1 0 14 0a7 7 0 1 0 -14 0z'],
    ['s', 'M10 14 20 4h2'],
    ['f', 'M14.95 9.05 13.96 12.3 11.7 10.04z'],
    ['f', 'M8.7 14a1.3 1.3 0 1 0 2.6 0a1.3 1.3 0 1 0 -2.6 0z'],
  ],
  dimdiameter: [
    ['t', 'M4 12a8 8 0 1 0 16 0a8 8 0 1 0 -16 0z'],
    ['g', 'M4 12a8 8 0 1 0 16 0a8 8 0 1 0 -16 0z'],
    ['s', 'M6.34 17.66 17.66 6.34'],
    ['f', 'M17.66 6.34 16.67 9.59 14.41 7.33z'],
    ['f', 'M6.34 17.66 7.33 14.41 9.59 16.67z'],
  ],
  dimordinate: [
    ['g', 'M4 20h17M4 20V3'],
    ['t', 'M9 13h9v7H9z'],
    ['s', 'M9 13V5M18 13V5M7 5h4M16 5h4'],
    ['f', 'M2.4 18.4h3.2v3.2h-3.2z'],
  ],
  block: [
    ['gd', 'M3 3h18v18H3z'],
    ['t', 'M6 9a3 3 0 1 0 6 0a3 3 0 1 0 -6 0z'],
    ['s', 'M6 9a3 3 0 1 0 6 0a3 3 0 1 0 -6 0z'],
    ['t', 'M12 13h6v5h-6z'],
    ['s', 'M12 13h6v5h-6z'],
  ],
  insert: [
    ['t', 'M10 10h11v11H10z'],
    ['s', 'M10 10h11v11H10z'],
    ['s', 'M13 15.5a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0 -5 0z'],
    ['s', 'M3 3l7.5 7.5M10.5 4.5v6h-6'],
  ],
  move: [
    ['gd', 'M3 13h8v8H3z'],
    ['t', 'M13 3h8v8h-8z'],
    ['s', 'M13 3h8v8h-8z'],
    ['s', 'M8.5 15.5 15.5 8.5M11.5 8.5h4v4'],
  ],
  copy: [
    ['t', 'M3 13h8v8H3z'],
    ['s', 'M3 13h8v8H3z'],
    ['t', 'M13 3h8v8h-8z'],
    ['s', 'M13 3h8v8h-8z'],
    ['s', 'M8.5 15.5 15.5 8.5M11.5 8.5h4v4'],
  ],
  rotate: [
    ['t', 'M9 9h6v6H9z'],
    ['s', 'M19 12A7 7 0 1 1 16.95 7.05M13.41 7.05H16.95V3.51'],
    ['f', 'M10.8 10.8h2.4v2.4h-2.4z'],
  ],
  scale: [
    ['t', 'M3 14h7v7H3z'],
    ['s', 'M3 14h7v7H3z'],
    ['gd', 'M3 3h18v18H3z'],
    ['s', 'M9 15l9-9M13 6h5v5'],
  ],
  mirror: [
    ['gd', 'M12 2v20'],
    ['t', 'M10 6 3 18h7z'],
    ['s', 'M10 6 3 18h7z'],
    ['s', 'M14 6l7 12h-7z'],
  ],
  stretch: [
    ['gd', 'M3 7h9v10H3z'],
    ['t', 'M3 7h18v10H3z'],
    ['s', 'M3 7h18v10H3z'],
    ['s', 'M11 12h7M16 10l2 2-2 2'],
  ],
  trim: [
    ['s', 'M12 3v18'],
    ['s', 'M3 12h9'],
    ['gd', 'M12 12h9'],
    ['s', 'M16 8l4 8M20 8l-4 8'],
  ],
  extend: [
    ['s', 'M20 3v18'],
    ['s', 'M3 12h8'],
    ['gd', 'M11 12h9'],
    ['s', 'M14 9l3 3-3 3'],
  ],
  fillet: [
    ['gd', 'M4 10V4h6'],
    ['s', 'M4 20V10a6 6 0 0 1 6-6h10'],
  ],
  chamfer: [
    ['gd', 'M4 10V4h6'],
    ['s', 'M4 20V10l6-6h10'],
  ],
  offset: [
    ['g', 'M3 19l6-6 4 4 8-8'],
    ['s', 'M3 13l6-6 4 4 8-8'],
    ['s', 'M17 19v-6M15 15l2-2 2 2'],
  ],
  break: [
    ['s', 'M2 12h7M15 12h7'],
    ['f', 'M7.4 10.4h3.2v3.2h-3.2z'],
    ['f', 'M13.4 10.4h3.2v3.2h-3.2z'],
    ['g', 'M11 8l2 8'],
  ],
  join: [
    ['s', 'M2 12h7M15 12h7'],
    ['s', 'M6 9l3 3-3 3M18 9l-3 3 3 3'],
    ['f', 'M10.8 10.8h2.4v2.4h-2.4z'],
  ],
  explode: [
    ['t', 'M9 9h6v6H9z'],
    ['s', 'M9 9h6v6H9z'],
    ['s', 'M12 2v4M12 18v4M2 12h4M18 12h4M5 5l2.5 2.5M16.5 16.5 19 19M19 5l-2.5 2.5M5 19l2.5-2.5'],
  ],
  arrayrect: [
    ['g', 'M3 3h4v4h-4z'],
    ['g', 'M10 3h4v4h-4z'],
    ['g', 'M17 3h4v4h-4z'],
    ['g', 'M3 10h4v4h-4z'],
    ['g', 'M10 10h4v4h-4z'],
    ['g', 'M17 10h4v4h-4z'],
    ['t', 'M3 17h4v4h-4z'],
    ['s', 'M3 17h4v4h-4z'],
    ['g', 'M10 17h4v4h-4z'],
    ['g', 'M17 17h4v4h-4z'],
  ],
  arraypolar: [
    ['f', 'M10.8 10.8h2.4v2.4h-2.4z'],
    ['t', 'M17 12a2 2 0 1 0 4 0a2 2 0 1 0 -4 0z'],
    ['s', 'M17 12a2 2 0 1 0 4 0a2 2 0 1 0 -4 0z'],
    ['g', 'M13.5 18.06a2 2 0 1 0 4 0a2 2 0 1 0 -4 0z'],
    ['g', 'M6.5 18.06a2 2 0 1 0 4 0a2 2 0 1 0 -4 0z'],
    ['g', 'M3 12a2 2 0 1 0 4 0a2 2 0 1 0 -4 0z'],
    ['g', 'M6.5 5.94a2 2 0 1 0 4 0a2 2 0 1 0 -4 0z'],
    ['g', 'M13.5 5.94a2 2 0 1 0 4 0a2 2 0 1 0 -4 0z'],
  ],
  draworder: [
    ['g', 'M3 3h11v11H3z'],
    ['t', 'M10 10h11v11H10z'],
    ['s', 'M10 10h11v11H10z'],
  ],
  matchprop: [
    ['s', 'M4 20l6-6'],
    ['t', 'M10 14l3 3 7-7-3-3z'],
    ['s', 'M10 14l3 3 7-7-3-3z'],
    ['g', 'M3 4h8M3 8h5'],
  ],
  erase: [
    ['t', 'M3 14l8-8 7 7-8 8z'],
    ['s', 'M3 14l8-8 7 7-8 8z'],
    ['s', 'M7 10l7 7M10 21h11'],
  ],
  dist: [
    ['s', 'M4 16h16'],
    ['f', 'M2.4 14.4h3.2v3.2h-3.2z'],
    ['f', 'M18.4 14.4h3.2v3.2h-3.2z'],
    ['g', 'M8 16v-3M12 16v-5M16 16v-3'],
  ],
  area: [
    ['t', 'M4 18l3-12 10 2 3 10z'],
    ['s', 'M4 18l3-12 10 2 3 10z'],
    ['f', 'M2.4 16.4h3.2v3.2h-3.2z'],
    ['f', 'M5.4 4.4h3.2v3.2h-3.2z'],
    ['f', 'M15.4 6.4h3.2v3.2h-3.2z'],
    ['f', 'M18.4 16.4h3.2v3.2h-3.2z'],
  ],
  list: [
    ['s', 'M10 6h11M10 12h11M10 18h11'],
    ['s', 'M3 4h4v4H3z'],
    ['s', 'M3 12a2 2 0 1 0 4 0a2 2 0 1 0 -4 0z'],
    ['s', 'M3 20l2-4 2 4z'],
  ],
  id: [
    ['g', 'M4 3v17h17'],
    ['gd', 'M14 9v11M4 9h10'],
    ['s', 'M14 4v10M9 9h10'],
    ['f', 'M12.6 9a1.4 1.4 0 1 0 2.8 0a1.4 1.4 0 1 0 -2.8 0z'],
  ],
  zoomWindow: [
    ['gd', 'M7.5 8h5v4h-5z'],
    ['s', 'M4 10a6 6 0 1 0 12 0a6 6 0 1 0 -12 0z'],
    ['s', 'M14.5 14.5 21 21'],
  ],
  zoomPrevious: [
    ['s', 'M4 10a6 6 0 1 0 12 0a6 6 0 1 0 -12 0z'],
    ['s', 'M14.5 14.5 21 21'],
    ['s', 'M13 10H7.5M9.5 8l-2 2 2 2'],
  ],
  mview: [
    ['s', 'M3 5h18v14H3z'],
    ['t', 'M6 8h12v8H6z'],
    ['g', 'M6 8h12v8H6z'],
    ['s', 'M8 14l3-3 2 2 3-3'],
  ],
  layerNew: [
    ['t', 'M12 4 3 9l9 5 9-5z'],
    ['s', 'M12 4 3 9l9 5 9-5z'],
    ['g', 'M3 14l9 5 3-1.7'],
    ['s', 'M19 14v7M15.5 17.5h7'],
  ],
  layerPurge: [
    ['t', 'M12 4 3 9l9 5 9-5z'],
    ['s', 'M12 4 3 9l9 5 9-5z'],
    ['g', 'M3 14l9 5 3-1.7'],
    ['s', 'M16 15l5 5M21 15l-5 5'],
  ],
} as const satisfies Record<string, readonly CadMark[]>;

export type CadIconName = keyof typeof CAD_ICONS;

const STROKE = {
  fill: 'none',
  stroke: 'currentColor',
  strokeWidth: 1.75,
  strokeLinecap: 'round',
  strokeLinejoin: 'round',
} as const;

/** A drafting glyph, sized like the application's icons; the button that holds it has the name. */
export function CadIcon({ name, size = 18 }: { name: CadIconName; size?: number }) {
  return (
    <svg
      className="svg-icon cad-glyph"
      width={size}
      height={size}
      viewBox="0 0 24 24"
      aria-hidden="true"
      focusable="false"
      data-glyph={name}
    >
      {CAD_ICONS[name].map(([kind, d], i) =>
        kind === 'f' ? (
          <path key={i} d={d} fill="currentColor" />
        ) : kind === 't' ? (
          <path key={i} d={d} fill="currentColor" opacity={0.3} />
        ) : (
          <path
            key={i}
            d={d}
            {...STROKE}
            {...(kind === 's' ? {} : { opacity: 0.55 })}
            {...(kind === 'gd' ? { strokeDasharray: '2 2' } : {})}
          />
        ),
      )}
    </svg>
  );
}
