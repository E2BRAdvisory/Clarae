import { expect, test, openVault, readVaultFile } from './support';

test('folders hidden by name, and the eye button left of the sort menu', async ({ page }) => {
  await openVault(page, {
    'Top.md': '# Top',
    '_Library/a.md': '# A',
    'CLAUDE/b.md': '# B',
    'Notes/Excalidraw/c.md': '# C',
  });
  const tree = page.getByRole('tree');
  await expect(tree.getByRole('treeitem', { name: /_Library/ })).toBeVisible();

  // The rules, from Settings › Files & links.
  await page.getByRole('button', { name: 'Settings' }).click();
  await page.getByRole('button', { name: 'Files & links', exact: true }).click();
  await page
    .getByLabel('Folders to hide')
    .fill(['startsWith::_', 'CLAUDE', 'endsWith::Excalidraw'].join('\n'));
  await page.keyboard.press('Escape');

  await expect(tree.getByRole('treeitem', { name: /_Library/ })).toHaveCount(0);
  await expect(tree.getByRole('treeitem', { name: /CLAUDE/ })).toHaveCount(0);
  await expect(tree.getByRole('treeitem', { name: /Top/ })).toBeVisible();

  // The eye button sits right before the sort menu and shows them again, dimmed.
  const toggle = page.getByRole('button', { name: 'Show hidden folders' });
  await expect(toggle).toHaveAttribute('aria-pressed', 'false');
  expect(await toggle.evaluate((b) => b.nextElementSibling?.getAttribute('aria-label') ?? '')).toBe(
    'Sort files',
  );
  await toggle.click();
  await expect(tree.getByRole('treeitem', { name: /_Library/ })).toHaveClass(/rule-hidden/);
  await page.getByRole('button', { name: 'Hide hidden folders' }).click();
  await expect(tree.getByRole('treeitem', { name: /_Library/ })).toHaveCount(0);

  // The rules are the vault's: written to .clarae/editor.json.
  await expect
    .poll(async () => readVaultFile(page, '.clarae/editor.json'))
    .toContain('startsWith::_');
});
