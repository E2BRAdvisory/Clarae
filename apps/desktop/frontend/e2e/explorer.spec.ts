import type { Locator } from '@playwright/test';
import { expect, test, listVaultFiles, openVault, readVaultFile } from './support';

/**
 * Like dragAndDrop of support.ts, but the source is held as an element handle: a row the move takes
 * out of the tree is gone before dragend, and a locator would wait for it.
 */
async function dragOnto(source: Locator, target: Locator): Promise<void> {
  const box = await target.boundingBox();
  if (!box) throw new Error('drop target is not visible');
  const point = { clientX: box.x + 20, clientY: box.y + box.height / 2 };
  const src = await source.elementHandle();
  const page = source.page();
  const dataTransfer = await page.evaluateHandle(() => new DataTransfer());
  await src.dispatchEvent('dragstart', { dataTransfer });
  for (const type of ['dragenter', 'dragover', 'drop'] as const)
    await target.dispatchEvent(type, { dataTransfer, ...point });
  await src.dispatchEvent('dragend', { dataTransfer });
  await dataTransfer.dispose();
  await src.dispose();
}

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

test('drag and drop moves into a folder, once, and refuses a folder into its subfolder', async ({
  page,
}) => {
  await openVault(page, {
    'Loose.md': '# Loose',
    'Projects/Alpha/plan.md': '# Plan',
  });
  const tree = page.getByRole('tree');
  const item = (name: RegExp) => tree.getByRole('treeitem', { name });

  // A note dropped on a folder goes into it (and not, as well, to the root of the vault).
  await dragOnto(item(/Loose/), item(/Projects/));
  await expect.poll(async () => listVaultFiles(page)).toContain('Projects/Loose.md');
  expect(await listVaultFiles(page)).not.toContain('Loose.md');

  // A folder dropped on its own subfolder stays where it is.
  await item(/Projects/).click();
  await expect(item(/Alpha/)).toBeVisible();
  await dragOnto(item(/^Projects/), item(/Alpha/));
  await page.waitForTimeout(300);
  expect(await listVaultFiles(page)).toContain('Projects/Alpha/plan.md');
});

test('a custom icon from the context menu, drawn in the tree, without any request elsewhere', async ({
  page,
}) => {
  await openVault(page, { 'Projects/plan.md': '# Plan' });
  // From here on, every request must stay on the app's own origin (the catalogs are chunks of the app).
  const origin = new URL(page.url()).origin;
  const foreign: string[] = [];
  page.on('request', (r) => {
    const url = new URL(r.url());
    if (['http:', 'https:'].includes(url.protocol) && url.origin !== origin) foreign.push(r.url());
  });
  const projects = page.getByRole('tree').getByRole('treeitem', { name: /Projects/ });
  await projects.click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Change icon…' }).click();
  await page.getByRole('searchbox', { name: 'Search icons' }).fill('rocket launch');
  await page.getByRole('button', { name: 'RocketLaunch', exact: true }).click();
  await expect(projects.locator('.custom-icon')).toBeVisible();
  await expect
    .poll(async () => readVaultFile(page, '.clarae/icons.json'))
    .toContain('"Projects": "mui:RocketLaunch"');
  // Font Awesome too.
  await projects.click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Change icon…' }).click();
  await page.getByRole('radio', { name: 'Font Awesome (solid)' }).click();
  await page.getByRole('searchbox', { name: 'Search icons' }).fill('rocket');
  await page.getByRole('button', { name: 'rocket', exact: true }).click();
  await expect
    .poll(async () => readVaultFile(page, '.clarae/icons.json'))
    .toContain('"Projects": "fa-solid:rocket"');
  expect(foreign).toEqual([]);
});
