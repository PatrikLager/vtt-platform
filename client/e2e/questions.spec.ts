import { test, expect, type Page } from "@playwright/test";
import { asDM } from "./as-dm";
import { fixture } from "./setup";

const { base, tokens, ids } = fixture("questions");

test.afterAll(async ({ browser }) => {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto(`${base}/?token=${tokens.dm}`);
  await page.locator(".dm").waitFor({ timeout: 15_000 });
  const end = page.locator('[data-action="end-session"]');
  if ((await end.count()) > 0) await end.click();
  await ctx.close();
});

async function openAs(page: Page, token: string) {
  await page.goto(`${base}/?token=${token}`);
  await expect(page.locator(".conn")).toHaveText("connected", { timeout: 15_000 });
}

// VTT-1459 VTT-1460
test("a player replies to the question their character is asked, and the DM breaks one off", async ({ browser }) => {
  const [dmCtx, playerCtx] = await Promise.all([browser.newContext(), browser.newContext()]);
  const [dm, player] = await Promise.all([dmCtx.newPage(), playerCtx.newPage()]);
  const party = "ACTOR_KIND_PARTY_MEMBER";
  const drink = { resources: { drink: { current: 0, max: 5 } } };
  const tackle = { useAbility: { actorId: "act-ada", abilityId: "tackle", targetIds: ["act-bo"] } };
  await openAs(dm, tokens.dm);
  // A Footing of 0, which every face of the die reaches, so each tackle asks.
  await asDM(dm, tokens.dm, [
    { startSession: { name: "Questions" } },
    { loadAdventure: { adventureId: "cellar-rats" } },
    { addActor: { actor: {
      actorId: "act-ada", name: "Ada", kind: party, teamId: "hollis-corner", attributes: { brawn: 3, grit: 2 }, ...drink,
      references: { tackle: { entryId: "tackle", place: "moves" } },
    } } },
    { addActor: { actor: {
      actorId: "act-bo", name: "Bo", kind: party, teamId: "mara-corner", attributes: { brawn: 1, grit: 2, footing: 0 }, ...drink,
    } } },
    { grantActorControl: { actorId: "act-ada", participantId: ids.player, kind: party } },
    { placeToken: { tokenId: "tok-ada", sceneId: "cellar", actorId: "act-ada", position: { x: 2, y: 3 } } },
    { placeToken: { tokenId: "tok-bo", sceneId: "cellar", actorId: "act-bo", position: { x: 3, y: 3 } } },
    tackle,
  ]);
  await openAs(player, tokens.player);

  const asked = player.locator(".question");
  await expect(asked.locator(".wording")).toHaveText("What does the tackle do?", { timeout: 10_000 });
  await expect(asked.locator('[data-action="break-off-use"]')).toHaveCount(0);
  await expect(dm.locator(".question .wording")).toHaveText("What does the tackle do?");
  await asked.getByRole("button", { name: "Rattle their skull" }).click();

  await expect(player.locator('.token[data-token-id="tok-bo"] .dot')).toHaveCount(1, { timeout: 10_000 });
  await expect(asked).toHaveCount(0);
  await expect(dm.locator(".question")).toHaveCount(0);
  await expect(player.locator(".feed")).toContainText("the reply: Rattle their skull");

  await asDM(dm, tokens.dm, [tackle]);
  await expect(asked).toHaveCount(1, { timeout: 10_000 });
  dm.once("dialog", (d) => void d.accept());
  await dm.locator('.question [data-action="break-off-use"]').click();
  await expect(asked).toHaveCount(0, { timeout: 10_000 });
  await expect(dm.locator(".question")).toHaveCount(0);
  await asDM(dm, tokens.dm, [{ moveToken: { tokenId: "tok-bo", to: { x: 4, y: 3 } } }]);

  await Promise.all([dmCtx.close(), playerCtx.close()]);
});
