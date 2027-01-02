import { expect, test, type Page } from "@playwright/test";

const SIZES = [
  { name: "desktop", width: 1280, height: 800 },
  { name: "mobile", width: 375, height: 812 },
];

/** Visible HUD buttons, texts and panels whose content is cut off or that leave their panel or the screen. */
const clipped = (page: Page) =>
  page.evaluate(() => {
    const bad: string[] = [];
    for (const el of document.querySelectorAll<HTMLElement>("#hud button, #hud dd, #hud dt, #hud p, #hud li, #hud .panel")) {
      const box = el.getBoundingClientRect();
      if (!box.width) continue;
      const panel = (el.parentElement!.closest(".panel:not(.popover), .popover") ?? document.body).getBoundingClientRect();
      const out = box.left < panel.left - 0.5 || box.right > panel.right + 0.5 || box.top < panel.top - 0.5 || box.bottom > panel.bottom + 0.5;
      if (out || el.scrollWidth > el.clientWidth + 1 || el.scrollHeight > el.clientHeight + 1) bad.push(`${el.className || el.tagName}: ${el.textContent}`);
    }
    return bad;
  });

for (const size of SIZES) {
  test(`the HUD shows its details on demand on ${size.name}`, async ({ page }) => {
    await page.setViewportSize(size);
    // The software renderer needs about a second per frame; fewer frames leave time for the HUD.
    await page.addInitScript(() => {
      window.requestAnimationFrame = (f) => window.setTimeout(() => f(performance.now()), 1000);
    });
    await page.goto("/?protocol=raft&lang=en&ao=0&shells=1", { waitUntil: "domcontentloaded" });
    const settings = page.locator("#hud-settings");
    const legend = page.locator("#hud-legend");
    const settingsToggle = page.locator('[data-action="settings"]');
    const legendToggle = page.locator('[data-action="legend"]');
    const feed = page.locator(".feed-list li");

    await expect(settingsToggle).toContainText("×");
    await expect(feed.first()).toBeVisible();
    await expect(page.locator(".roster")).toHaveCount(0);
    await expect(settings).toBeHidden();
    await expect(legend).toBeHidden();
    await expect(feed.filter({ visible: true })).toHaveCount(1);
    await expect(page.locator(".title-card .btn-primary")).toHaveCount(1);
    expect(await clipped(page)).toEqual([]);

    // Each popover closes on its button, on a press outside and on Escape.
    for (const [toggle, panel] of [[settingsToggle, settings], [legendToggle, legend]] as const) {
      for (const close of [() => toggle.click(), () => page.locator("h1").click(), () => page.keyboard.press("Escape")]) {
        await toggle.click();
        await expect(panel).toBeVisible();
        await expect(toggle).toHaveAttribute("aria-expanded", "true");
        expect(await clipped(page)).toEqual([]);
        await close();
        await expect(panel).toBeHidden();
        await expect(toggle).toHaveAttribute("aria-expanded", "false");
      }
    }
    // One at a time, also from the keyboard, which presses nothing outside.
    await settingsToggle.press("Enter");
    await legendToggle.press("Enter");
    await expect(settings).toBeHidden();
    await expect(settingsToggle).toHaveAttribute("aria-expanded", "false");
    await expect(legend).toBeVisible();

    // The settings act on the simulation and follow its clock events, without moving the card.
    const cardHeight = (await page.locator(".title-card").boundingBox())!.height;
    await settingsToggle.click();
    expect((await page.locator(".title-card").boundingBox())!.height).toBe(cardHeight);
    const autoSlow = page.getByRole("switch", { name: "Slow elections" });
    await expect(autoSlow).toHaveAttribute("aria-checked", "true");
    await autoSlow.click();
    await expect(autoSlow).toHaveAttribute("aria-checked", "false");
    await settings.locator('[data-scale="5"]').click();
    await expect(settingsToggle).toContainText("5×");
    await settings.locator('[data-n="3"]').click();
    await expect(page.locator('.stats [data-k="alive"]')).toHaveText("3 / 3");
    await expect(settings.locator(".conn")).toHaveText("Browser WebAssembly · Raft · Connected");
    await page.keyboard.press("Escape");

    await page.locator('[data-action="feed"]').click();
    await expect(feed.filter({ visible: true })).toHaveCount(6);
    await page.locator('[data-action="feed"]').click();
    await expect(feed.filter({ visible: true })).toHaveCount(1);

    await expect(page.locator(".feed-list")).toHaveAttribute("data-empty", "Waiting for the first event…");
    await page.locator('[data-action="lang"]').click();
    await expect(page.locator(".feed-list")).toHaveAttribute("data-empty", "等待第一個事件…");
    await expect(legendToggle).toHaveText("圖例");
    await settingsToggle.click();
    await expect(page.getByRole("switch", { name: "選舉時自動放慢" })).toBeVisible();
    await expect(settingsToggle).toHaveAttribute("aria-label", "設定 · 5× · 已連線");
    expect(await clipped(page)).toEqual([]);
  });
}

/** What is wrong with the open settings in this window; `short` allows them to scroll up and down. */
const settingsProblems = (page: Page, short: boolean) =>
  page.evaluate((short) => {
    const panel = document.querySelector<HTMLElement>("#hud-settings")!;
    const box = panel.getBoundingClientRect();
    const card = document.querySelector(".title-card")!.getBoundingClientRect();
    const bad: string[] = [];
    if (panel.scrollWidth > panel.clientWidth) bad.push(`scrolls sideways: ${panel.scrollWidth} in ${panel.clientWidth} px`);
    if (!short && panel.scrollHeight > panel.clientHeight) bad.push(`scrolls: ${panel.scrollHeight} in ${panel.clientHeight} px`);
    if (box.left < 0 || box.top < 0 || box.right > innerWidth || box.bottom > innerHeight) bad.push("leaves the window");
    if (box.top < card.bottom && box.left < card.right) bad.push("covers the card");
    panel.scrollTop = panel.scrollHeight;
    if (panel.querySelector(".conn")!.getBoundingClientRect().bottom > box.bottom) bad.push("its last line cannot be reached");
    panel.scrollTop = 0;
    return bad;
  }, short);

test("the settings fit in short windows of every width", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 600 });
  await page.addInitScript(() => {
    window.requestAnimationFrame = (f) => window.setTimeout(() => f(performance.now()), 1000);
  });
  await page.goto("/?protocol=raft&lang=en&ao=0&shells=1", { waitUntil: "domcontentloaded" });
  await page.locator('[data-action="settings"]').press("Enter");
  await expect(page.locator("#hud-settings")).toBeVisible();
  await expect(page.locator("#hud-settings .conn")).toContainText("Connected");

  const problems: Record<string, string[]> = {};
  for (const lang of ["en", "zh-Hant"]) {
    // 795 and 796 are the two sides of the width from which the settings open beside the card.
    for (const [width, height] of [[641, 600], [700, 600], [760, 600], [795, 600], [796, 600], [1280, 600], [667, 375], [844, 390]]) {
      await page.setViewportSize({ width, height });
      const found = await settingsProblems(page, height < 600);
      if (found.length) problems[`${lang} ${width}x${height}`] = found;
    }
    await page.locator('[data-action="lang"]').press("Enter"); // No press outside, so the settings stay open
  }
  expect(problems).toEqual({});
});
