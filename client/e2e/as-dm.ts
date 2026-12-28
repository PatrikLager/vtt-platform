import { expect, type Page } from "@playwright/test";

/** asDM sends the DM's commands on a raw socket, one at a time; any refusal fails the test. */
export async function asDM(page: Page, dmToken: string, commands: Record<string, unknown>[]) {
  const refused = await page.evaluate(
    async ([t, cs]) => {
      const ws = new WebSocket(`${location.origin.replace("http", "ws")}/ws?token=${t}&after=0`);
      await new Promise((r) => ws.addEventListener("open", r));
      const out: string[] = [];
      for (const [i, c] of cs.entries()) {
        const requestId = `e2e-dm-${i}`;
        const answer = new Promise<{ ok?: boolean; error?: string }>((r) =>
          ws.addEventListener("message", (m) => {
            const f = JSON.parse(String(m.data));
            if (f.result?.requestId === requestId) r(f.result);
          }),
        );
        ws.send(JSON.stringify({ requestId, ...c }));
        const res = await answer;
        if (!res.ok) out.push(`${Object.keys(c)[0]}: ${res.error}`);
      }
      ws.close();
      return out;
    },
    [dmToken, commands] as const,
  );
  expect(refused).toEqual([]);
}

/**
 * holdTeam has the campaign hold the team teamId, neutral toward every team it
 * already holds, and sends nothing when it holds the team already.
 */
export async function holdTeam(page: Page, dmToken: string, teamId: string) {
  const held = await page.evaluate(
    async ([t]) => {
      const ws = new WebSocket(`${location.origin.replace("http", "ws")}/ws?token=${t}&after=0`);
      const teams: string[] = [];
      await new Promise<void>((done) => {
        let head = -1;
        ws.addEventListener("message", (m) => {
          const f = JSON.parse(String(m.data));
          if (f.catchUpHead) head = Number(f.catchUpHead.headSequence ?? 0);
          if (f.event?.teamAdded) teams.push(String(f.event.teamAdded.teamId));
          if (head === 0 || (head > 0 && Number(f.event?.sequence ?? 0) >= head)) done();
        });
      });
      ws.close();
      return teams;
    },
    [dmToken] as const,
  );
  if (held.includes(teamId)) return;
  const stances = held.map((id) => ({ teamId: id, stance: "STANCE_NEUTRAL" }));
  await asDM(page, dmToken, [{ addTeam: { teamId, name: teamId, stances } }]);
}
