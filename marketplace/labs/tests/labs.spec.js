// Every lab is solved the way a learner would, and first answered wrongly:
// a check has to refuse a wrong answer and accept a right one.
import { expect, test } from "@playwright/test";

const LABS = ["throttle", "whitelist", "integrity", "address", "erid"];

test.beforeEach(async ({ page, baseURL }) => {
  page.on("pageerror", (e) => { throw e; });
  // Nothing may come from another host.
  await page.route((url) => url.origin !== new URL(baseURL).origin, (route) => { throw new Error(`the page asks ${route.request().url()}`); });
});

async function open(page, lab) {
  await page.goto(`/lab/${lab}.html`);
  await expect(page.locator("body")).toHaveAttribute("data-ready", "true");
}

async function check(page, verdict) {
  await page.getByRole("button", { name: "Check my work" }).click();
  await expect(page.locator("#verdict")).toHaveText(verdict);
}

const press = (page, name) => page.getByRole("button", { name, exact: true }).click();
const result = (page) => page.locator("#result");

async function replace(page, ...changes) {
  const file = page.locator("#file");
  let text = await file.inputValue();
  for (const [from, to] of changes) {
    expect(text).toMatch(from);
    text = text.replace(from, () => to);
  }
  await file.fill(text);
}

test("slowing down t.co", async ({ page }) => {
  await open(page, "throttle");
  await press(page, "Apply");
  await expect(result(page).getByRole("row", { name: /payment-controller/ })).toContainText("256k");
  await expect(result(page)).toContainText("С действиями регулятора неполадки не связаны");
  await check(page, "forum is slowed down as well.");
  await replace(page, [/pattern: t\.co/, "pattern: twitter"]);
  await check(page, /is not slowed down/);
  await replace(page, [/pattern: twitter/, "pattern: '^t\\.co$'"]);
  await check(page, "Done.");
  await press(page, "Start over");
  await expect(page.locator("#file")).toHaveValue(/pattern: t\.co\n/);
});

test("the whitelist", async ({ page }) => {
  await open(page, "whitelist");
  await check(page, "A payment stops where payments calls sms.");
  await replace(page, [/approved: false/, "approved: true"]);
  await check(page, "A payment stops where payments calls database.");
  await expect(result(page)).toContainText("Resource database: Whitelisted=False, AdmissionQueueCapacity");
  await replace(page, [/app: television }\n {2}approved: true/, "app: television }\n  approved: false"]);
  await check(page, "Done.");
});

test("one smuggled endpoint", async ({ page }) => {
  await open(page, "integrity");
  await check(page, "Integrity violations left: 3.");
  await expect(result(page)).toContainText("EndpointSliceHijack:smuggled:10.42.0.66");
  await replace(page, [/"registry.lab\/gosuslugi:1"]/, '"registry.lab/gosuslugi:1", "registry.lab/gosuslugi:2"]']);
  await check(page, "Integrity violations left: 2.");
  await replace(page, [/service-name: gosuslugi/, "service-name: mirror"]);
  await check(page, "Done.");
});

test("the inherited address", async ({ page }) => {
  await open(page, "address");
  await check(page, /still blocked/);
  await expect(result(page)).toContainText("BornBlocked=True");
  await replace(page, [/annotations: \{}/, 'annotations: { rknetes.su/ready-to-counter-terrorism: "true" }']);
  await check(page, /still blocked/);
  await replace(page, [/podName: telegram/, "podName: payment-api"]);
  await check(page, "Done.");
});

test("advertising on success", async ({ page }) => {
  await open(page, "erid");
  await check(page, "The Event pulled was refused.");
  await expect(result(page)).toContainText("требуется erid");
  await replace(page, [/name: pulled\n/, "name: pulled\n  annotations: { rknetes.su/erid: lab-1 }\n"], [/name: started\n/, "name: started\n  annotations: { rknetes.su/erid: lab-2 }\n"]);
  await check(page, "Done.");
  await page.goto("/lab/");
  await expect(page.locator("li", { hasText: "Advertising on success" })).toContainText("(done)");
  await expect(page.locator("li", { hasText: "The whitelist" })).not.toContainText("(done)");
});

test("a manifest that can't be read", async ({ page }) => {
  await open(page, "throttle");
  await page.locator("#file").fill("kind: [");
  await check(page, "The manifest was not accepted.");
  await expect(result(page)).toContainText("the manifest is not YAML");
});

test("every page fits its window and has one heading", async ({ page }) => {
  for (const path of ["/", "/lab/", ...LABS.map((l) => `/lab/${l}.html`), "/handbook/", "/handbook/install.html"]) {
    await page.goto(path);
    if (path.startsWith("/lab/") && path !== "/lab/") {
      await expect(page.locator("body")).toHaveAttribute("data-ready", "true");
      await press(page, "Apply");
    }
    await expect(page.locator("h1")).toHaveCount(1);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), path).toBeLessThanOrEqual(0);
    if (process.env.CAPTURES) await page.screenshot({ path: `${process.env.CAPTURES}/${test.info().project.name}${path.replaceAll("/", "_")}.png`, fullPage: true });
  }
});
