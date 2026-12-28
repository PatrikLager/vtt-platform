import { test, expect, type Page, type BrowserContext } from "@playwright/test";
import { fixture } from "./setup";
import { asDM } from "./as-dm";

// The demo gate for presence and actor control (spec §8), against the SHIPPED
// binary with TWO real browser contexts.
//
// Every beat below was reachable in unit tests long before it was reachable by
// a person: the contract, both folds, authz and the MCP tools all carried
// grant/revoke while the gateway's ToEvent had no arm and the client had no
// control. Two separate reviews found those two halves. So this file is not
// decoration — it is the only thing in the repo that asserts a HUMAN can do
// what the feature claims, in a browser, end to end.
//
// The screenshots are the deliverable as much as the assertions: Patrik
// reviews from a phone, so "what did each person see" has to be an artifact.

const { base, tokens, ids } = fixture("handover");

// Each test starts where the one before it leaves the table, so run them in
// order and skip the rest when one fails.
test.describe.configure({ mode: "serial" });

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

async function expectNoRefusal(page: Page, step: string) {
  if ((await page.locator(".toast").count()) === 0) return;
  const text = (await page.locator(".toast").textContent()) ?? "";
  throw new Error(`${step}: it was refused — ${text}`);
}

async function openAs(page: Page, role: keyof typeof tokens) {
  await page.goto(`${base}/?token=${tokens[role]}`);
  await expect(page.locator(".conn")).toHaveText("connected", { timeout: 15_000 });
}

/** The actor ids this file creates, kept distinct from table.spec.ts's. */
const FIRST = "act-hand-a";
const SECOND = "act-hand-b";

// VTT-579 VTT-917
test("a DM hands a second character over, and the player keeps both across a reconnect",
  async ({ browser }) => {
    // Two CONTEXTS, not two pages: a page shares localStorage with its
    // context, and the whole point is two people holding different invites.
    const dmCtx: BrowserContext = await browser.newContext();
    const playerCtx: BrowserContext = await browser.newContext();
    const dm = await dmCtx.newPage();
    const player = await playerCtx.newPage();

    // --- beat 1: the table, with both people in it ----------------------
    await openAs(dm, "dm");
    await dm.locator('[data-field="session-name"]').fill("Handover Night");
    await dm.locator('[data-action="start-session"]').click();
    await expect(dm.locator(".session")).toContainText("Handover Night", { timeout: 10_000 });
    await dm.getByRole("button", { name: /^Load / }).first().click();
    await expect(dm.locator(".grid")).toBeVisible({ timeout: 10_000 });
    const sceneId = await dm.locator(".grid").getAttribute("data-scene-id");

    await openAs(player, "player");
    // Presence: the DM learns someone joined WITHOUT reloading. This is the
    // frame, not a refresh — nothing here navigates the DM's page.
    await expect(dm.locator(".participant")).toContainText(["Lera"], { timeout: 10_000 });
    await dm.screenshot(shot("h1-dm-sees-the-player-arrive"));

    // --- beat 2: characters exist, and NOBODY holds them -----------------
    //
    // This is how a campaign actually starts (spec §3.1): you log in with no
    // character and the DM assigns one or more afterwards. The creation form
    // has no controller box at all — the committed adventure's own actors
    // carry no controller either, they are DM-run until somebody hands them
    // over. What it DOES ask is what each creature is, which is a different
    // question and the one the author always knows the answer to.
    //
    // It also puts the sharpest case on camera. Granting onto an EMPTY set is
    // the one shape where controller_id actually MOVES: everywhere else the
    // mirror is controller_ids[0] and a grant appends, so it does not change.
    // That is precisely the transition the Go/TS fold divergence shipped on.
    await dm.locator('[data-field="add-team-id"]').fill("cast");
    await dm.locator('[data-field="add-team-name"]').fill("The Cast");
    for (const toward of await dm.locator(".add-team-toward").all()) {
      await toward.selectOption("STANCE_NEUTRAL");
    }
    await dm.locator('[data-action="add-team"]').click();
    await expect(dm.locator('.add-actor-team option[value="cast"]')).toHaveCount(1, { timeout: 10_000 });
    await expectNoRefusal(dm, "add team");
    for (const [id, name] of [[FIRST, "Ash"], [SECOND, "Bram"]] as const) {
      await dm.locator('[data-field="actor-id"]').fill(id);
      await dm.locator('[data-field="actor-name"]').fill(name);
      // Both are player characters waiting to be assigned, and the form makes
      // the DM say so (actor-kind Task 7) — the server refuses an add_actor
      // that states no kind.
      await dm.locator(".actor-kind").selectOption("ACTOR_KIND_PARTY_MEMBER");
      await dm.locator(".add-actor-team").selectOption("cast");
      await dm.locator('[data-action="add-actor"]').click();
      await dm.waitForTimeout(300);
      await expectNoRefusal(dm, `add actor ${id}`);
      // Wait for each answer before the next round refills its boxes: a press
      // sends nothing while its command is unanswered (VTT-523).
      await expect(dm.locator('[data-field="actor-id"]')).toHaveValue("");

      await dm.locator('[data-field="token-id"]').fill(`tok-${id}`);
      await dm.locator('[data-field="token-scene"]').fill(sceneId ?? "");
      await dm.locator('[data-field="token-actor"]').fill(id);
      await dm.locator('[data-action="place-token"]').click();
      await dm.waitForTimeout(300);
      await expectNoRefusal(dm, `place token for ${id}`);
      await expect(dm.locator('[data-field="token-id"]')).toHaveValue("");
    }
    await expect(dm.locator(`[data-token-id="tok-${SECOND}"]`)).toBeVisible({ timeout: 10_000 });

    // Lera holds NOTHING yet, so she is a spectator: the perch, on nobody,
    // offering both characters (VTT-917).
    // Asserted before any grant, so every change after it means something.
    const panel = player.locator(".player");
    const perch = player.locator(".perch");
    await expect(perch).toBeVisible({ timeout: 10_000 });
    await expect(perch.locator(".perched-on")).toHaveText("Perched on: nobody");
    await expect(perch.getByRole("button", { name: "Ash" })).toBeVisible({ timeout: 10_000 });
    await expect(perch.getByRole("button", { name: "Bram" })).toBeVisible();
    await expect(panel).toHaveCount(0);
    await player.screenshot(shot("h2-player-holds-nothing-yet"));

    // --- beat 3: THE DM ASSIGNS, through their own console ---------------
    const give = async (actorId: string, label: string) => {
      const row = dm.locator(`.control-actor[data-actor="${actorId}"]`);
      await expect(row).toBeVisible({ timeout: 10_000 });
      await row.locator(".grant-target").selectOption(ids.player);
      // THE SECOND QUESTION, and the console refuses without it — kind is asked
      // at every grant rather than stamped once (visibility spec §5.1), because
      // a charmed monster becomes a player's to run and then becomes a monster
      // again. This spec predated that requirement and clicked Grant with the
      // field still blank, so the console refused LOCALLY and nothing was ever
      // sent. Here that surfaced immediately, at the expectNoRefusal one line
      // below, which reads the toast the console's own guard raised — which is
      // why that helper no longer calls it a refusal by the server.
      await row.locator(".grant-kind").selectOption("ACTOR_KIND_PARTY_MEMBER");
      await row.locator(".grant").click();
      await dm.waitForTimeout(400);
      await expectNoRefusal(dm, `grant ${actorId}`);
      // The DM's own panel names the holder — by DISPLAY NAME, not a uuid.
      await expect(row.locator(".held-who")).toContainText("Lera", { timeout: 10_000 });
      await dm.screenshot(shot(label));
    };

    // The FIRST assignment: an empty set gains its first controller, so
    // controller_id moves from "" to Lera. Asserted on the player's side with
    // no reload — the grant crossed the wire and both folds applied it.
    await give(FIRST, "h3-dm-assigns-the-first-character");
    await expect(panel.getByRole("button", { name: "Ash" })).toBeVisible({ timeout: 10_000 });
    await player.screenshot(shot("h4-player-gains-a-character"));

    // The SECOND: one person holding two characters through one connection,
    // which is what spec §3.1 means by controlling many actors at once.
    await give(SECOND, "h5-dm-assigns-a-second-character");
    await expect(panel.getByRole("button", { name: "Bram" })).toBeVisible({ timeout: 10_000 });
    await expect(panel.getByRole("button", { name: "Ash" })).toBeVisible();
    await player.screenshot(shot("h6-player-with-both-characters"));

    // --- beat 3b: one character at a time, switched by its chip ---------
    //
    // The owner's ruling of 2026-10-15: the board empties and the other log
    // replays. Ash is watched: the default at Ash's grant, kept at Bram's.
    await expect(panel.getByRole("button", { name: "Ash" })).toHaveClass("chip sel", { timeout: 10_000 });
    await panel.getByRole("button", { name: "Bram" }).click();
    await expect(panel.getByRole("button", { name: "Bram" })).toHaveClass("chip sel", { timeout: 10_000 });
    await expect(panel.getByRole("button", { name: "Ash" })).toHaveClass("chip");
    await expect(player.locator(`[data-token-id="tok-${SECOND}"]`)).toBeVisible({ timeout: 10_000 });
    await expect(player.getByText("Cannot fold the log")).toHaveCount(0);
    await player.screenshot(shot("h6b-player-switches-to-bram"));

    // A reload comes back on Bram, who is not first by id: Ash is the default.
    await player.reload();
    await expect(player.locator(".conn")).toHaveText("connected", { timeout: 15_000 });
    await expect(panel.getByRole("button", { name: "Bram" })).toHaveClass("chip sel", { timeout: 10_000 });
    await expect(panel.getByRole("button", { name: "Ash" })).toHaveClass("chip");
    await expect(player.locator(`[data-token-id="tok-${SECOND}"]`)).toBeVisible({ timeout: 10_000 });
    await player.screenshot(shot("h6b2-player-reloaded-on-bram"));

    await panel.getByRole("button", { name: "Ash" }).click();
    await expect(panel.getByRole("button", { name: "Ash" })).toHaveClass("chip sel", { timeout: 10_000 });
    await expect(panel.getByRole("button", { name: "Bram" })).toHaveClass("chip");
    await expect(player.locator(`[data-token-id="tok-${FIRST}"]`)).toBeVisible({ timeout: 10_000 });
    await expect(player.getByText("Cannot fold the log")).toHaveCount(0);
    await player.screenshot(shot("h6c-player-back-on-ash"));

    // --- beat 4: the player leaves, and the table is told ----------------
    await playerCtx.close();
    await expect(dm.locator(".participant")).not.toContainText(["Lera"], { timeout: 20_000 });
    await dm.screenshot(shot("h7-dm-sees-the-player-leave"));

    // --- beat 5: they come back, and still hold both ---------------------
    const backCtx = await browser.newContext();
    const back = await backCtx.newPage();
    await openAs(back, "player");
    // Control is CAMPAIGN-scoped and presence is connection-scoped (spec
    // §3.1): losing the connection must not lose the characters.
    const backPanel = back.locator(".player");
    await expect(backPanel.getByRole("button", { name: "Ash" })).toBeVisible({ timeout: 15_000 });
    await expect(backPanel.getByRole("button", { name: "Bram" })).toBeVisible();
    await expect(dm.locator(".participant")).toContainText(["Lera"], { timeout: 10_000 });
    await back.screenshot(shot("h8-player-back-with-both"));

    await backCtx.close();
    await dmCtx.close();
  });

// "a DM hands a second character over, and the player keeps both across a
// reconnect" leaves Lera holding Ash and Bram. Revoking both leaves her on Ash,
// her last (the owner's ruling "Stay on Tobbe"), with the perch.
// VTT-917 VTT-923 VTT-605 VTT-606
test("the DM takes a player's only character back, and the player chooses another shoulder",
  async ({ browser }) => {
    const dmCtx = await browser.newContext();
    const playerCtx = await browser.newContext();
    const dm = await dmCtx.newPage();
    const player = await playerCtx.newPage();
    await openAs(dm, "dm");
    await openAs(player, "player");
    const panel = player.locator(".player");
    await expect(panel.getByRole("button", { name: "Ash" })).toHaveClass("chip sel", { timeout: 15_000 });

    for (const [actorId, name] of [[SECOND, "Bram"], [FIRST, "Ash"]] as const) {
      const row = dm.locator(`.control-actor[data-actor="${actorId}"]`);
      await row.locator('[data-action="revoke-actor-control"]').click();
      await dm.waitForTimeout(400);
      await expectNoRefusal(dm, `revoke ${actorId}`);
      await expect(row.locator(".held-who")).toHaveCount(0, { timeout: 10_000 });
      await expect(player.locator(".toast")).toHaveText(`You no longer play ${name}.`, { timeout: 10_000 });
    }

    const perch = player.locator(".perch");
    await expect(perch).toBeVisible({ timeout: 10_000 });
    await expect(perch.locator(".perched-on")).toHaveText("Perched on: Ash");
    await expect(panel).toHaveCount(0);
    await player.screenshot(shot("h11-player-perched-after-the-revoke"));

    // Off every shoulder first, so what Bram's log shows is shown by the switch.
    await perch.getByRole("button", { name: "No shoulder" }).click();
    await expect(perch.locator(".perched-on")).toHaveText("Perched on: nobody", { timeout: 10_000 });
    await expect(player.locator(".feed .mechanical")).toHaveCount(0, { timeout: 10_000 });
    await expect(player.locator(`[data-token-id="tok-${SECOND}"]`)).toHaveCount(0);

    await perch.getByRole("button", { name: "Bram" }).click();
    await expect(perch.locator(".perched-on")).toHaveText("Perched on: Bram", { timeout: 10_000 });
    await expect(player.locator(`[data-token-id="tok-${SECOND}"]`)).toBeVisible({ timeout: 10_000 });
    await expect(player.locator(".feed .mechanical")).not.toHaveCount(0, { timeout: 10_000 });
    await player.screenshot(shot("h12-player-on-bram"));

    // VTT-579 and VTT-606, for a participant who controls no party member.
    await player.reload();
    await expect(player.locator(".conn")).toHaveText("connected", { timeout: 15_000 });
    await expect(player.locator(".perch .perched-on")).toHaveText("Perched on: Bram", { timeout: 10_000 });
    await expect(player.locator(".toast")).toHaveCount(0);

    await playerCtx.close();
    await dmCtx.close();
  });

// "the DM takes a player's only character back, and the player chooses another
// shoulder" leaves Lera holding nothing.
// VTT-889 VTT-890 VTT-901 VTT-902 VTT-903 VTT-906 VTT-917 VTT-923
test("the DM makes a player a spectator, and they perch", async ({ browser }) => {
  const dmCtx = await browser.newContext();
  const playerCtx = await browser.newContext();
  const dm = await dmCtx.newPage();
  const player = await playerCtx.newPage();
  // Every promotion the DM's window sends: the send, not only its effect.
  const promotions: unknown[] = [];
  dm.on("websocket", (ws) =>
    ws.on("framesent", (f) => {
      const c = JSON.parse(String(f.payload)) as { promoteParticipant?: unknown };
      if (c.promoteParticipant) promotions.push(c.promoteParticipant);
    }),
  );
  await openAs(dm, "dm");
  let sockets = 0;
  player.on("websocket", () => sockets++);
  await openAs(player, "player");
  const panel = player.locator(".player");
  const perch = player.locator(".perch");
  const role = dm.locator(`.roster-row[data-participant="${ids.player}"] .role`);
  await expect(perch).toBeVisible({ timeout: 15_000 });
  await expect(role).toHaveText("spectator", { timeout: 10_000 });

  const party = "ACTOR_KIND_PARTY_MEMBER";
  await asDM(dm, tokens.dm, [
    { grantActorControl: { actorId: FIRST, participantId: ids.player, kind: party } },
    { grantActorControl: { actorId: SECOND, participantId: ids.player, kind: party } },
  ]);
  // Her window follows the grants on the connection it has, with no reload.
  await expect(panel.getByRole("button", { name: "Bram" })).toBeVisible({ timeout: 15_000 });
  await expect(panel.getByRole("button", { name: "Ash" })).toBeVisible();
  await expect(perch).toHaveCount(0);
  await expect(role).toHaveText("player", { timeout: 10_000 });
  for (const actorId of [FIRST, SECOND]) {
    await expect(dm.locator(`.control-actor[data-actor="${actorId}"] .held-who`)).toContainText("Lera", { timeout: 10_000 });
  }
  await panel.getByRole("button", { name: "Bram" }).click();
  await expect(panel.getByRole("button", { name: "Bram" })).toHaveClass("chip sel", { timeout: 10_000 });
  await dm.screenshot(shot("h13-dm-before-make-spectator"));

  let asked = "";
  dm.once("dialog", (d) => {
    asked = d.message();
    void d.accept();
  });
  await dm.locator(`[data-action="demote-${ids.player}"]`).click();
  await expect(role).toHaveText("spectator", { timeout: 15_000 });
  expect(asked).toBe("Make Lera a spectator? They no longer control Ash and Bram.");
  expect(promotions).toEqual([{ participantId: ids.player, role: "spectator" }]);
  for (const actorId of [FIRST, SECOND]) {
    await expect(dm.locator(`.control-actor[data-actor="${actorId}"] .held-who`)).toHaveCount(0, { timeout: 10_000 });
  }
  await dm.screenshot(shot("h14-dm-made-lera-a-spectator"));

  // Losing her last character leaves her on the party member she watched.
  await expect(perch.locator(".perched-on")).toHaveText("Perched on: Bram", { timeout: 15_000 });
  await expect(panel).toHaveCount(0);
  // Both ways on the connection she opened, with no reload (VTT-906).
  expect(sockets).toBe(1);
  await player.screenshot(shot("h15-player-perched-as-a-spectator"));

  await playerCtx.close();
  await dmCtx.close();
});

// SKIPPED, and the reason is worth more than the screenshot would have been.
//
// Manual reconnect WORKS and is covered — client/test/app.test.ts drives a real
// socket close and asserts the button appears and redials at after=<lastSeq>,
// and TestAForceClosedClientIsAnnouncedGone covers the server-side force-close.
// What is missing is a PHOTOGRAPH, not the behaviour.
//
// Four attempts, each of which was wrong in a different and instructive way:
//   1. context.setOffline leaves the WebSocket OPEN. Chromium stops traffic
//      but does not tear it down, so onclose never fires and the status never
//      reaches "closed".
//   2. Waiting for the server's no-progress budget on an IDLE table does
//      nothing either — store/subscribe.go's timer only runs while an event is
//      WAITING. A silent connection is never dropped, deliberately: a
//      slow-but-alive client must not be severed.
//   3. Playwright's 30s default test timeout expires INSIDE the 35s wait the
//      mechanism needs.
//   4. The fixture's server is shared across this file, so the handover test
//      above has already opened a session and the console shows End where this
//      one expected Start.
// With all four corrected the browser still does not observe the close, and
// going further means inventing machinery that exists only to be photographed.
//
// Un-skip if a way is found to close the socket from the page without faking
// it — that would be a genuine improvement, not a cosmetic one.
test.skip("a network drop while the table plays on ends in a Reconnect", async ({ browser }) => {
  // Patrik's scenario, exactly: your network goes down, THE TABLE CARRIES ON,
  // the server lets your connection go, and when you are back the client tells
  // you and offers a way in. Manual by spec §3.4 — the server cannot know when
  // a network returned, so the person decides.
  //
  // The traffic is not scenery, it is the mechanism, and two earlier versions
  // of this test failed by leaving it out:
  //   1. setOffline alone leaves the WebSocket OPEN. Chromium stops traffic
  //      but does not tear it down, so onclose never fires and the status
  //      never reaches "closed".
  //   2. Waiting for the server's no-progress budget on an IDLE table also
  //      does nothing — store/subscribe.go's timer only runs while an event is
  //      WAITING to be delivered. A silent connection is never dropped, and
  //      that is deliberate: a slow-but-alive client must not be severed.
  // So the DM below keeps appending events. THEN the budget applies, the
  // server drops the subscriber, and the reset lands when the link returns.
  test.setTimeout(180_000);

  const dmCtx = await browser.newContext();
  const playerCtx = await browser.newContext();
  const dm = await dmCtx.newPage();
  const player = await playerCtx.newPage();

  // NO session start here: the fixture's server is shared across this file, and
  // the handover test above already opened one. Starting a second would find
  // the console showing End rather than Start — the first version of this test
  // waited three minutes for a field that had been replaced.
  await openAs(dm, "dm");
  await openAs(player, "player");
  await playerCtx.setOffline(true);

  // The table plays on for longer than the store's no-progress budget
  // (SubscriberNoProgressTimeout, 30s), so the player's subscriber has events
  // waiting and makes no progress on any of them.
  for (let i = 0; i < 12; i++) {
    await dm.locator('[data-field="note-key"]').fill(`outage-${i}`);
    await dm.locator('[data-field="note-title"]').fill(`Beat ${i}`);
    await dm.locator('[data-field="note-text"]').fill(`the torches gutter (${i})`);
    await dm.getByRole("button", { name: "Save" }).first().click();
    await dm.waitForTimeout(3_000);
  }

  await playerCtx.setOffline(false);
  await expect(player.locator(".reconnect")).toBeVisible({ timeout: 40_000 });
  await player.screenshot(shot("h9-connection-dropped-offering-reconnect"));

  await player.locator(".reconnect").click();
  await expect(player.locator(".conn")).toHaveText("connected", { timeout: 20_000 });
  // And the replay resumes rather than restarting: the narration that happened
  // during the outage is there.
  await expect(player.locator(".notes")).toContainText("the torches gutter", { timeout: 15_000 });
  await player.screenshot(shot("h10-reconnected-and-caught-up"));

  await playerCtx.close();
  await dmCtx.close();
});
