import { expect, skipOnWeb, test } from './support';

// The welcome screen fills the window with one background and keeps its card in the middle, also
// on desktop where the terminal layout wraps it (M34-S1).
test('the welcome screen fills the window and centres its card', async ({ page }) => {
  skipOnWeb('vault.local-folder', 'the web has no welcome screen: the console opens the vault');
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto('/');
  const welcome = page.locator('main.welcome');
  const card = welcome.locator('.card');
  await expect(card.getByRole('button', { name: 'Open folder as vault' })).toBeVisible();
  // On desktop the terminal layout wraps the screen: the case that used to shrink it to the card.
  await expect(page.locator('.terminal-work > main.welcome')).toHaveCount(1);
  const w = (await welcome.boundingBox())!;
  const c = (await card.boundingBox())!;
  expect(Math.round(w.x)).toBe(0);
  expect(Math.round(w.width)).toBe(1280);
  // centred horizontally (a pixel of rounding either way)
  expect(Math.abs(c.x + c.width / 2 - (w.x + w.width / 2))).toBeLessThanOrEqual(1);
  expect(Math.abs(c.y + c.height / 2 - (w.y + w.height / 2))).toBeLessThanOrEqual(1);
});
