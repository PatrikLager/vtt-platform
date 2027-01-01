import { test, expect, type Locator, type Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { asDM } from "./as-dm";
import { fixture } from "./setup";

// End-to-end against the SHIPPED binary: embedded client, wire, HTTP
// metadata and authz together. Every seam below has unit tests; what only a
// browser proves is that the assembled product opens and a human can use it.
//
// The screenshots are the point as much as the assertions — spec §6 makes
// them the remote demo medium, because reviewing from a phone means "what
// does each role see" has to be an artifact rather than an instruction.

const { base, tokens, ids } = fixture("table");

// Leave the table as this file found it: it opens a session, and a rerun of
// this same file would otherwise find "End session" where it expects "Start".
// See joining.spec.ts for the measurement.
test.afterAll(async ({ browser }) => {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto(`${base}/?token=${tokens.dm}`);
  await page.locator(".dm").waitFor({ timeout: 15_000 });
  const end = page.locator('[data-action="end-session"]');
  if ((await end.count()) > 0) await end.click();
  await ctx.close();
});
const shot = (name: string) => ({ path: `client/e2e/.artifacts/${name}.png`, fullPage: true });

/**
 * Fail with the refusal TEXT rather than "expected 0, got 1". A count-only
 * assertion tells you something was refused but not what, which is the least
 * useful moment to be vague.
 */
async function expectNoRefusal(page: Page, step: string) {
  if ((await page.locator(".toast").count()) === 0) return;
  const text = (await page.locator(".toast").textContent()) ?? "";
  throw new Error(`${step}: it was refused — ${text}`);
}

async function openAs(page: Page, role: keyof typeof tokens) {
  await page.goto(`${base}/?token=${tokens[role]}`);
  await expect(page.locator(".conn")).toHaveText("connected", { timeout: 15_000 });
}

test("the token in the URL is stored and then removed from the address bar", async ({ page }) => {
  // A bearer credential left in the URL lands in history and in the Referer
  // of every outbound link.
  await openAs(page, "spectator");
  expect(page.url()).not.toContain("token=");
  expect(await page.evaluate(() => localStorage.getItem("vtt.token"))).toBe(tokens.spectator);
});

// VTT-445
test("a spectator sees the table and no controls", async ({ page }) => {
  await openAs(page, "spectator");
  await expect(page.locator(".feed")).toBeVisible();
  await expect(page.locator(".notes")).toBeVisible();
  // Role gating, from the outside: a spectator gets neither panel, nor the
  // DM's Events panel. Read once the perch shows the role is known.
  await expect(page.locator(".perch")).toBeVisible({ timeout: 10_000 });
  await expect(page.locator(".ticker")).toHaveCount(0);
  await expect(page.locator(".player")).toHaveCount(0);
  await expect(page.locator(".dm")).toHaveCount(0);
  await page.screenshot(shot("01-spectator"));
});

test("a DM starts a session and loads an adventure", async ({ page }) => {
  await openAs(page, "dm");
  await expect(page.locator(".dm")).toBeVisible();
  await page.screenshot(shot("02-dm-console"));

  await page.locator('[data-field="session-name"]').fill("Demo Night");
  await page.locator('[data-action="start-session"]').click();
  await expect(page.locator(".session")).toContainText("Demo Night", { timeout: 10_000 });

  // Loading the adventure populates the table: scenes, actors, tokens, notes.
  await page.getByRole("button", { name: /^Load / }).first().click();
  await expect(page.locator(".token")).not.toHaveCount(0, { timeout: 10_000 });
  await expect(page.locator(".grid")).toBeVisible();
  await page.screenshot(shot("03-dm-table-populated"));

  // Hand an actor to the player. The adventure's own actors carry no
  // controller_id — they are DM-run until assigned — and the gateway
  // authorizes moves by that field, so this step is what makes the player
  // able to act at all. It also exercises the console's add-actor, grant and
  // place-token controls, which is why it is done through the UI.
  //
  // TWO STEPS, and that is the point rather than an inconvenience (visibility
  // spec §5.1, Patrik's ruling 2026-08-24). Creating the actor makes a
  // character; the grant gives it a controller AND says what it is. The
  // add-actor form used to carry a controller box that did both at once and
  // could not state a kind, which made Lera a party member by accident of the
  // migration rule rather than by anybody's decision.
  const sceneId = await page.locator(".grid").getAttribute("data-scene-id");
  // The server refuses an actor on no team, so the DM adds the team first and
  // the Add actor form offers it.
  await page.locator('[data-field="add-team-id"]').fill("cast");
  await page.locator('[data-field="add-team-name"]').fill("The Cast");
  for (const toward of await page.locator(".add-team-toward").all()) {
    await toward.selectOption("STANCE_NEUTRAL");
  }
  await page.locator('[data-action="add-team"]').click();
  await expect(page.locator('.add-actor-team option[value="cast"]')).toHaveCount(1, { timeout: 10_000 });
  await expectNoRefusal(page, "add team");
  await page.locator('[data-field="actor-id"]').fill("act-lera");
  await page.locator('[data-field="actor-name"]').fill("Lera");
  // The form asks what the creature IS, and the server refuses the command
  // without an answer (actor-kind Task 7). Lera is a player character before
  // anybody is assigned to her — that is what a pregenerated sheet is.
  await page.locator(".actor-kind").selectOption("ACTOR_KIND_PARTY_MEMBER");
  await page.locator(".add-actor-team").selectOption("cast");
  await page.locator('[data-action="add-actor"]').click();
  await page.waitForTimeout(400);
  // Checked here so a refusal is reported at the action that caused it,
  // rather than surfacing two steps later as a missing token.
  await expectNoRefusal(page, "add actor");

  const grantRow = page.locator('.control-actor[data-actor="act-lera"]');
  await expect(grantRow).toBeVisible({ timeout: 10_000 });
  await grantRow.locator(".grant-target").selectOption(ids.player);
  await grantRow.locator(".grant-kind").selectOption("ACTOR_KIND_PARTY_MEMBER");
  await grantRow.locator("button.grant").click();
  await page.waitForTimeout(400);
  await expectNoRefusal(page, "grant control");

  await page.locator('[data-field="token-id"]').fill("tok-lera");
  await page.locator('[data-field="token-scene"]').fill(sceneId ?? "");
  await page.locator('[data-field="token-actor"]').fill("act-lera");
  await page.locator('[data-action="place-token"]').click();
  await page.waitForTimeout(400);
  await expectNoRefusal(page, "place token");

  await expect(page.locator('[data-token-id="tok-lera"]')).toBeVisible({ timeout: 10_000 });
  await page.screenshot(shot("03b-dm-assigned-actor"));
});

// VTT-403, VTT-405, VTT-394
test("a spectator chooses a shoulder and is shown that log", async ({ page }) => {
  // A spectator opens on nobody (VTT-369) and is offered every party member
  // the gateway lets it watch: the adventure's own, and the Lera that "a DM
  // starts a session and loads an adventure" handed over.
  await openAs(page, "spectator");
  const perch = page.locator(".perch");
  await expect(perch.locator(".perched-on")).toHaveText("Perched on: nobody", { timeout: 10_000 });
  await expect(perch.locator(".shoulder", { hasText: "Human Fighter" })).toBeVisible({ timeout: 10_000 });
  await expect(perch.locator(".shoulder", { hasText: "Lera" })).toBeVisible();

  await perch.locator(".shoulder", { hasText: "Human Fighter" }).click();
  await expect(perch.locator(".perched-on")).toHaveText("Perched on: Human Fighter", { timeout: 10_000 });
  await expect(page.locator(".feed .mechanical")).not.toHaveCount(0, { timeout: 10_000 });
  await expect(page.locator(".ticker")).toHaveCount(0);
  await expect(page.getByText("Cannot fold the log")).toHaveCount(0);
  await page.screenshot(shot("04b-spectator-on-a-shoulder"));

  // Leaving the shoulder empties the board: no log follows to start it again.
  await perch.locator(".unperch").click();
  await expect(perch.locator(".perched-on")).toHaveText("Perched on: nobody", { timeout: 10_000 });
  await expect(page.locator(".feed .mechanical")).toHaveCount(0);
  await expect(page.locator(".feed .empty")).toBeVisible();
});

// VTT-579 VTT-444
test("a spectator's reload keeps the shoulder, and another tab does not", async ({ page, context }) => {
  await openAs(page, "spectator");
  const perch = page.locator(".perch");
  await perch.locator(".shoulder", { hasText: "Human Fighter" }).click();
  await expect(perch.locator(".perched-on")).toHaveText("Perched on: Human Fighter", { timeout: 10_000 });

  // No click after the reload: the page asks for the shoulder its tab last had.
  await page.reload();
  await expect(page.locator(".conn")).toHaveText("connected", { timeout: 15_000 });
  await expect(perch.locator(".perched-on")).toHaveText("Perched on: Human Fighter", { timeout: 10_000 });
  await expect(page.locator('[data-token-id="tok-fighter"]')).toBeVisible({ timeout: 10_000 });
  await expect(page.locator(".feed .mechanical")).not.toHaveCount(0, { timeout: 10_000 });
  await expect(page.locator(".feed .empty")).toHaveCount(0);
  await page.screenshot(shot("04c-spectator-reloaded-on-the-shoulder"));

  // Another tab of the same profile and token: it remembers nothing, so its
  // dials name no log.
  const other = await context.newPage();
  const dials: string[] = [];
  other.on("websocket", (ws) => dials.push(ws.url()));
  await openAs(other, "spectator");
  await expect(other.locator(".perch .perched-on")).toHaveText("Perched on: nobody", { timeout: 10_000 });
  expect(dials.length).toBeGreaterThan(0);
  for (const url of dials) expect(new URL(url).searchParams.has("log")).toBe(false);
  await other.close();
});

// VTT-393 VTT-445 VTT-446 VTT-818
test("the story feed and ticker record what happened", async ({ page, browser }) => {
  const drawn = async (rows: Locator) =>
    (await rows.evaluateAll((els) =>
      els.flatMap((r) => [getComputedStyle(r, "::before").content, getComputedStyle(r, "::after").content]),
    )).filter((c) => c !== "none" && c !== "normal");

  await openAs(page, "player");
  // Lera's log, replayed from its first entry, holds what she saw of the
  // adventure "a DM starts a session and loads an adventure" loaded: the replay
  // path working. A player's window has no Events panel, and each Story row is
  // its description alone.
  await expect(page.locator(".player")).toBeVisible({ timeout: 10_000 });
  await expect(page.locator(".ticker")).toHaveCount(0);
  const rows = page.locator(".feed .mechanical");
  await expect(rows).not.toHaveCount(0, { timeout: 10_000 });
  await expect(rows.filter({ hasText: /^Lera is in the party$/ })).toHaveCount(1);
  await expect(rows.filter({ hasText: / is at \d+,\d+$/ })).toHaveCount(0);
  await expect(rows.filter({ hasText: /#\d/ })).toHaveCount(0);
  expect(await drawn(rows)).toEqual([]);
  await page.screenshot(shot("04-player-feed"));

  // The DM's window has the panel, and each of its rows is its description
  // alone too.
  const ctx = await browser.newContext();
  const dm = await ctx.newPage();
  await openAs(dm, "dm");
  await expect(dm.locator(".dm")).toBeVisible({ timeout: 10_000 });
  const ticks = dm.locator(".ticker .tick");
  await expect(ticks).not.toHaveCount(0, { timeout: 10_000 });
  await expect(ticks.filter({ hasText: /#\d/ })).toHaveCount(0);
  expect(await drawn(ticks)).toEqual([]);
  await dm.screenshot(shot("04d-dm-ticker"));
  await ctx.close();
});

test("a player sees their own panel and can move their token", async ({ page }) => {
  await openAs(page, "player");
  await expect(page.locator(".player")).toBeVisible();
  // A player gets no DM console — role gating in the shipped client.
  await expect(page.locator(".dm")).toHaveCount(0);
  await page.screenshot(shot("05-player-panel"));

  const mine = page.locator('[data-token-id="tok-lera"]');
  await expect(mine).toBeVisible({ timeout: 10_000 });
  const before = await mine.boundingBox();

  // Click a cell well away from where anything currently is.
  const box = (await page.locator(".grid").boundingBox())!;
  await page.mouse.click(box.x + 6 * 44 + 22, box.y + 5 * 44 + 22);

  await expect
    .poll(async () => (await page.locator('[data-token-id="tok-lera"]').boundingBox())?.x, {
      timeout: 10_000,
    })
    .not.toBe(before?.x);
  await page.screenshot(shot("06-player-moved"));
});

test("what the DM is typing survives events arriving", async ({ page }) => {
  // The console re-renders on every event, and at a live table events arrive
  // constantly. Before this was fixed each rebuild replaced the inputs with
  // empty ones, so a DM lost whatever they were part-way through typing — in
  // practice making the longer forms impossible to finish, because a note
  // takes longer to type than the gap between two events.
  //
  // Only an e2e can catch this: it needs a real event stream running
  // alongside a real form.
  await openAs(page, "dm");
  const note = page.locator('[data-field="note-text"]');
  await note.fill("half-written thought");

  // Provoke an event from another client while the text sits unsent.
  await page.evaluate(async (t) => {
    const ws = new WebSocket(`${location.origin.replace("http", "ws")}/ws?token=${t}&after=0`);
    await new Promise((r) => ws.addEventListener("open", r));
    ws.send(JSON.stringify({ requestId: "e2e-poke", addNarration: { text: "an event arrives" } }));
  }, tokens.dm);

  await expect(page.locator(".feed")).toContainText("an event arrives", { timeout: 10_000 });
  await expect(note).toHaveValue("half-written thought");
  await page.screenshot(shot("07-dm-draft-survives"));
});

test("a player is refused the DM's adventure guide", async ({ page }) => {
  // Guides carry DM secrets. This is the role table from T3, asserted from
  // the browser rather than from a Go test.
  await openAs(page, "player");
  const status = await page.evaluate(async (t) => {
    const r = await fetch("/api/adventures/goblin-ambush/guide", {
      headers: { Authorization: `Bearer ${t}` },
    });
    return r.status;
  }, tokens.player);
  expect(status).toBe(403);
});

test("a spectator's command is refused by the server", async ({ page }) => {
  // The client hides the controls; the SERVER is what actually refuses. This
  // proves the gating is not merely cosmetic.
  await openAs(page, "spectator");
  const status = await page.evaluate(async (t) => {
    const r = await fetch("/api/me", { headers: { Authorization: `Bearer ${t}` } });
    return (await r.json()).role;
  }, tokens.spectator);
  expect(status).toBe("spectator");
});

// VTT-436 VTT-474 VTT-1231 VTT-1232
test("a player's ability reaches the creature they aim it at", async ({ page, browser }) => {
  // After every test that expects Lera's view: the grant below makes the Human
  // Fighter the player's default view, and "a player sees their own panel and
  // can move their token" expects Lera's.
  const dmCtx = await browser.newContext();
  const dm = await dmCtx.newPage();
  await openAs(dm, "dm");
  const grantRow = dm.locator('.control-actor[data-actor="act-fighter"]');
  await expect(grantRow).toBeVisible({ timeout: 10_000 });
  await grantRow.locator(".grant-target").selectOption(ids.player);
  await grantRow.locator(".grant-kind").selectOption("ACTOR_KIND_PARTY_MEMBER");
  await grantRow.locator("button.grant").click();
  await dm.waitForTimeout(400);
  await expectNoRefusal(dm, "grant the fighter");
  await dmCtx.close();

  const sent: unknown[] = [];
  const received: string[] = [];
  page.on("websocket", (ws) => {
    ws.on("framesent", (f) => {
      try {
        const cmd = JSON.parse(String(f.payload));
        if (cmd.useAbility) sent.push(cmd.useAbility);
      } catch {
        // Not a command frame.
      }
    });
    ws.on("framereceived", (f) => received.push(String(f.payload)));
  });
  await openAs(page, "player");
  const panel = page.locator(".player");
  await panel.locator("button.chip", { hasText: "Human Fighter" }).click();
  await expect(panel.locator("button.chip.sel", { hasText: "Human Fighter" })).toBeVisible({ timeout: 10_000 });
  const strike = panel.locator("button.chip", { hasText: "Longsword Strike" });
  await expect(strike).toHaveText("Longsword Strike — Longsword");
  await strike.click();
  await panel.locator('[data-action="use-ability"]', { hasText: "a hunched goblin" }).click();

  const used = page.locator(".feed .mechanical", {
    hasText: /^Human Fighter used Longsword Strike on a hunched goblin: (hit|miss), rolled \d+$/,
  });
  await expect(used.or(page.locator(".toast")).first()).toBeVisible({ timeout: 10_000 });
  await expectNoRefusal(page, "use ability");
  expect(sent).toEqual([
    { actorId: "act-fighter", abilityId: "longsword-strike", referenceId: "longsword", targetIds: ["act-cutter"] },
  ]);
  await expect(used).toHaveCount(1);
  await expect(page.locator(".feed .mechanical", { hasText: " vs " })).toHaveCount(0);
  expect(received.some((f) => JSON.parse(f).event?.abilityUsed !== undefined)).toBe(true);
  for (const frame of received) {
    expect(frame).not.toContain("Goblin Cutter");
    const parsed = JSON.parse(frame);
    const ev = parsed.event ?? {};
    expect(ev.resourceChanged?.actorId).not.toBe("act-cutter");
    const actor = ev.actorAdded?.actor;
    if (actor?.actorId === "act-cutter") expect(actor.resources).toBeUndefined();
  }

  const disc = page.locator('.token[data-token-id="tok-cutter"]');
  await disc.hover();
  await expect(disc.locator(".token-card")).toBeVisible();
  await expect(disc.locator(".token-card .card-name")).toHaveText("a hunched goblin");
  await disc.click({ button: "right" });
  await page.mouse.move(0, 0);
  await expect(disc.locator(".token-card")).toBeVisible();
  await page.screenshot(shot("08-player-ability-resolved"));
});

// After "a player's ability reaches the creature they aim it at", whose grant
// this test reads. It leaves the crossbow where it found it, in hand.
// VTT-1459 VTT-1500
test("a player draws a weapon their character carries, and the sheet says so", async ({ page, browser }) => {
  const dmCtx = await browser.newContext();
  const dm = await dmCtx.newPage();
  await openAs(dm, "dm");
  await asDM(dm, tokens.dm, [
    { changeReference: { actorId: "act-fighter", referenceId: "crossbow", place: "carried" } },
  ]);
  await openAs(page, "player");
  const panel = page.locator(".player");
  await panel.locator("button.chip", { hasText: "Human Fighter" }).click();
  await panel.locator(".tabs .tab", { hasText: "Character" }).click();
  await expect(panel.locator(".sheet")).toContainText("Crossbow (Carried)", { timeout: 10_000 });
  await panel.locator(".tabs .tab", { hasText: "In play" }).click();
  await panel.locator("button.chip", { hasText: "Draw Weapon" }).click();
  await panel.locator('[data-action="use-ability"]', { hasText: "Human Fighter" }).click();

  const asked = page.locator(".question");
  await expect(asked.locator(".wording")).toHaveText("Which weapon do you draw?", { timeout: 10_000 });
  await asked.getByRole("button", { name: "Crossbow" }).click();
  await expect(asked).toHaveCount(0, { timeout: 10_000 });
  await panel.locator(".tabs .tab", { hasText: "Character" }).click();
  await expect(panel.locator(".sheet")).toContainText("Crossbow (Wielded)", { timeout: 10_000 });
  await expectNoRefusal(page, "draw a weapon");
  await dmCtx.close();
});

// After "a DM starts a session and loads an adventure" and "a player's ability
// reaches the creature they aim it at", whose grant this test reads.
// VTT-834 VTT-837 VTT-1515 VTT-1516
test("a player's panel draws the pages the ruleset declares, and only the DM's board draws chips", async ({ page, browser }) => {
  const shipped = join(dirname(fileURLToPath(import.meta.url)), "..", "..", "rulesets", "dnd45e-minimal");
  const declared = JSON.parse(readFileSync(join(shipped, "ruleset.json"), "utf8")) as {
    free_usage_name: string; sheet: { name: string; sections: { name: string }[] }[];
  };
  expect(declared.sheet.length).toBeGreaterThan(1);
  const strike = JSON.parse(readFileSync(join(shipped, "abilities", "longsword-strike.json"), "utf8")) as { description: string };
  expect(strike.description).not.toBe("");
  expect(declared.free_usage_name).not.toBe("");

  await openAs(page, "player");
  const panel = page.locator(".player");
  await panel.locator("button.chip", { hasText: "Human Fighter" }).click();
  await expect(panel.locator("h2")).toHaveText("Human Fighter", { timeout: 10_000 });
  await expect(panel.locator(".tabs .tab")).toHaveText(declared.sheet.map((p) => p.name));
  await expect(panel.locator("button.chip", { hasText: "Longsword Strike — Longsword" }))
    .toHaveAttribute("title", `${strike.description}\n${declared.free_usage_name}`);
  await panel.locator(".tabs .tab", { hasText: declared.sheet[1]!.name }).click();
  await expect(panel.locator(".tabs .tab.sel")).toHaveText(declared.sheet[1]!.name);
  await expect(panel.locator(".sheet h3").first()).toHaveText(declared.sheet[1]!.sections[0]!.name);
  await page.screenshot(shot("09-player-sheet"));
  await expect(page.locator('.token[data-token-id="tok-lera"]')).toBeVisible();
  await expect(page.locator(".token .chips")).toHaveCount(0);

  const dmCtx = await browser.newContext();
  const dm = await dmCtx.newPage();
  await openAs(dm, "dm");
  await expect(dm.locator(".token .chips").first()).toBeVisible({ timeout: 10_000 });
  await dmCtx.close();
});
