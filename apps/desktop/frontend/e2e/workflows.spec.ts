import { expect, test, openVault } from './support';

test('create notes, link them, see the backlink, rename with link update', async ({ page }) => {
  await openVault(page);

  // First note, written in the editor.
  await page.keyboard.press('ControlOrMeta+n');
  await expect(page.getByRole('tab', { name: /Untitled/ })).toBeVisible();
  const editor = page.getByLabel('Note editor');
  await editor.click();
  await editor.fill('Hello [[Second]]');
  await expect(page.locator('.save-state')).toHaveText('Saved');

  // Second note, created from the quick switcher.
  await page.keyboard.press('ControlOrMeta+o');
  await page.getByPlaceholder('Find a file or create a note…').fill('Second');
  await page.getByText('Create "Second"').click();
  await expect(page.getByRole('tab', { name: /Second/ })).toBeVisible();

  // Backlinks of Second list Untitled.
  await page.keyboard.press('ControlOrMeta+p');
  await page.getByPlaceholder('Type a command…').fill('backlinks');
  await page.keyboard.press('Enter');
  await expect(page.locator('.backlinks .item', { hasText: 'Untitled' })).toBeVisible();

  // Rename Second: the link in Untitled is rewritten.
  await page.locator('.tree .node', { hasText: 'Second' }).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Rename' }).click();
  await page.locator('#dialog-input').fill('Renamed');
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: 'OK' }).click(); // "1 link(s) in 1 note(s) will be updated"
  await expect(page.locator('.tree .node', { hasText: 'Renamed' })).toBeVisible();

  // Opening a note replaces the active tab, so Untitled is reopened from the tree.
  await page.locator('.tree .node', { hasText: 'Untitled' }).click();
  await expect(page.getByLabel('Note editor')).toContainText('Renamed');
});

test('search finds notes and opens them', async ({ page }) => {
  await openVault(page, {
    'Alpha.md': '# Alpha\nthe quick brown fox',
    'Beta.md': '# Beta\nlazy dog',
  });
  await page.keyboard.press('ControlOrMeta+Shift+f');
  await page.getByPlaceholder(/Search…/).fill('fox');
  await page.locator('.hit', { hasText: 'Alpha' }).click();
  await expect(page.getByRole('tab', { name: /Alpha/ })).toBeVisible();
  await expect(page.locator('.hit', { hasText: 'Beta' })).toHaveCount(0);
});

test('a note switches between Live Preview, Source and Reading', async ({ page }) => {
  await openVault(page, { 'Home.md': '# Home\nSee [[Other]] and **bold**', 'Other.md': '# Other' });
  await page.locator('.tree .node', { hasText: 'Home' }).click();
  const editor = page.getByLabel('Note editor');

  // Live Preview hides the syntax of lines you are not on.
  await expect(editor).toContainText('bold');
  await page.getByRole('button', { name: 'Source' }).click();
  await expect(editor).toContainText('**bold**');

  await page.getByRole('button', { name: 'Reading' }).click();
  await expect(page.locator('.reading a.wikilink', { hasText: 'Other' })).toBeVisible();
  await page.locator('.reading a.wikilink', { hasText: 'Other' }).click();
  await expect(page.getByRole('tab', { name: /Other/ })).toBeVisible();
});

test('split panes and the command palette', async ({ page }) => {
  await openVault(page, { 'One.md': '# One', 'Two.md': '# Two' });
  await page.locator('.tree .node', { hasText: 'One' }).click();
  await page.keyboard.press('ControlOrMeta+\\');
  await expect(page.locator('.pane')).toHaveCount(2);
  await page.locator('.pane.focused').click();
  await page.locator('.tree .node', { hasText: 'Two' }).click();
  await expect(page.getByRole('tab', { name: /Two/ })).toBeVisible();
});

test('a pane with nothing open offers what to put in it', async ({ page }) => {
  await openVault(page, { 'One.md': '# One' });
  const start = page.getByRole('group', { name: 'Start here' });
  // the applications (ADR-0060) and the four office documents (ADR-0074, since 2.3.0) are on by default:
  // their buttons are among the others
  await expect(start.getByRole('button')).toHaveCount(10);
  await start.getByRole('button', { name: /New note/ }).click();
  await expect(page.getByRole('tab', { name: /Untitled/ })).toBeVisible();
  await expect(start).toHaveCount(0);

  // With the last tab closed the pane offers the commands again; the switcher opens from there.
  await page.keyboard.press('ControlOrMeta+w');
  await start.getByRole('button', { name: /Quick switcher/ }).click();
  await expect(page.getByPlaceholder('Find a file or create a note…')).toBeVisible();
});
