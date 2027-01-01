import { expect, test } from "@playwright/test";

test("Bully renders the member roster and a nonblank 3D scene", async ({ page }, info) => {
  const errors: string[] = [];
  page.on("pageerror", error => errors.push(error.message));
  await page.goto("/?protocol=bully&lang=en&ao=0&slowmo=1", { waitUntil: "domcontentloaded" });
  await expect(page.getByRole("list", { name: "Member status" }).getByRole("listitem").first()).toBeVisible();
  await expect(page.locator(".member-label").first()).toBeVisible();
  const canvas = page.locator("canvas").first();
  await expect(canvas).toBeVisible();

  // Sample the composited canvas screenshot. WebGL may have discarded
  // the drawing buffer by the time a test tries to read it directly.
  await expect.poll(async () => {
    const png = await page.screenshot({
      style: "#hud, .member-label { visibility: hidden !important }",
    });
    return page.evaluate(async data => {
      const image = new Image();
      image.src = "data:image/png;base64," + data;
      await image.decode();
      const sample = document.createElement("canvas");
      sample.width = sample.height = 64;
      const ctx = sample.getContext("2d")!;
      ctx.drawImage(image, image.width * .35, image.height * .3,
        image.width * .3, image.height * .4, 0, 0, 64, 64);
      const pixels = new Uint32Array(ctx.getImageData(0, 0, 64, 64).data.buffer);
      return new Set(pixels).size;
    }, png.toString("base64"));
  }, { timeout: 90000 }).toBeGreaterThan(1);
  await info.attach("Bully HUD and scene", {
    body: await page.screenshot({ scale: "css" }),
    contentType: "image/png",
  });
  expect(errors).toEqual([]);
});
