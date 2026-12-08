import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { CAD_ICONS, CadIcon, type CadIconName } from './CadIcon';

describe('CadIcon', () => {
  it('draws every glyph with paths only, in currentColor and without a style attribute', () => {
    for (const name of Object.keys(CAD_ICONS) as CadIconName[]) {
      const { container, unmount } = render(<CadIcon name={name} />);
      const svg = container.querySelector('svg');
      expect(svg).toHaveAttribute('aria-hidden', 'true');
      const paths = svg!.querySelectorAll('path');
      expect(paths.length, name).toBeGreaterThan(0);
      for (const p of paths) {
        expect(p.getAttribute('d'), name).toMatch(/^M/);
        expect(p.hasAttribute('style')).toBe(false);
        expect([p.getAttribute('fill'), p.getAttribute('stroke')]).toContain('currentColor');
      }
      unmount();
    }
  });
});
