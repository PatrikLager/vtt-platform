// QA, derived from the ticket "Every actor is on a team, and each two teams
// have a stance", items 4, 5 and 11 (the actor half).
import "./support/dom";
import { describe, expect, test } from "bun:test";
import { fromJson, toJson } from "@bufbuild/protobuf";
import { EnvelopeSchema, type Envelope } from "../../contract/gen/ts/vtt/v1/events_pb";
import { ClientCommandSchema, type ClientCommand } from "../../contract/gen/ts/vtt/v1/commands_pb";
import { fold } from "../src/fold";
import { FoldError } from "../src/state";
import { addActor, setActorTeam } from "../src/commands";
import { renderDMConsole } from "../src/view/dm";
import { renderSpectator, type ViewExtras } from "../src/view/spectator";
import { renderPlayerPanel } from "../src/view/player";

type J = Record<string, unknown>;
const env = (seq: number, body: J): Envelope => fromJson(EnvelopeSchema, { sequence: String(seq), sessionId: "sess-1", ...body } as never);
const json = (c: ClientCommand): J => { const j = toJson(ClientCommandSchema, c) as J; delete j["requestId"]; return j; };

// Ids differ from names; three teams, so "the other team" is not "no team".
const SUN = "qa-sun", MOON = "qa-moon", TIDE = "qa-tide";
const NAMES: Record<string, string> = { [SUN]: "Sunward", [MOON]: "Moonbound", [TIDE]: "Tidewatch" };

function worldLog(gobTeam: string, heroTeam = SUN): Envelope[] {
  return [
    env(1, { teamAdded: { teamId: SUN, name: NAMES[SUN] } }),
    env(2, { teamAdded: { teamId: MOON, name: NAMES[MOON], stances: [{ teamId: SUN, stance: "STANCE_ENEMY" }] } }),
    env(3, { teamAdded: { teamId: TIDE, name: NAMES[TIDE], stances: [{ teamId: SUN, stance: "STANCE_NEUTRAL" }, { teamId: MOON, stance: "STANCE_ALLIED" }] } }),
    env(4, { actorAdded: { actor: { actorId: "hero", name: "Halvard", kind: "ACTOR_KIND_PARTY_MEMBER", teamId: heroTeam } } }),
    env(5, { actorAdded: { actor: { actorId: "gob", name: "Grik", kind: "ACTOR_KIND_NON_PARTY", teamId: gobTeam } } }),
  ];
}

function consoleFor(log: Envelope[], sent: ClientCommand[], ok = true): HTMLElement {
  return renderDMConsole({
    st: fold(log), participants: [], adventures: [], maps: [], abilities: [],
    guideFor: async () => null, joinLink: null, roster: null, origin: "http://qa.invalid",
    refreshSharing: () => {},
    send: async (c: ClientCommand) => { sent.push(c); return { ok, error: ok ? "" : "refused" } as never; },
    rerender: () => {}, notify: () => {}, confirm: () => true, doorsArmed: false, toggleDoors: () => {},
  });
}

const tick = () => new Promise((r) => setTimeout(r, 0));

function choose(sel: HTMLSelectElement, value: string) {
  sel.value = value;
  sel.dispatchEvent(new Event("input", { bubbles: true }));
  sel.dispatchEvent(new Event("change", { bubbles: true }));
}
function type(el: HTMLInputElement, value: string) {
  el.value = value;
  el.dispatchEvent(new Event("input", { bubbles: true }));
  el.dispatchEvent(new Event("change", { bubbles: true }));
}

describe("the client's fold of an actor's team", () => {
  // Ticket item 4: "An accepted one folds the team with the actor." and
  // "The client's fold likewise."
  test("an ActorAdded folds its team", () => {
    const st = fold(worldLog(MOON));
    expect(st.Actors["hero"]!.teamId).toBe(SUN);
    expect(st.Actors["gob"]!.teamId).toBe(MOON);
  });

  // VTT-1271
  test("an ActorTeamChanged replaces the team of the actor it names, and no other's", () => {
    const st = fold([...worldLog(MOON), env(6, { actorTeamChanged: { actorId: "gob", teamId: TIDE } })]);
    expect(st.Actors["gob"]!.teamId).toBe(TIDE);
    expect(st.Actors["hero"]!.teamId).toBe(SUN);
    expect(st.Actors["gob"]!.name).toBe("Grik");
  });

  // VTT-1272
  test("an ActorTeamChanged naming an actor the fold does not hold is refused", () => {
    expect(() => fold([...worldLog(MOON), env(6, { actorTeamChanged: { actorId: "nobody", teamId: SUN } })])).toThrow(FoldError);
  });

  // Ticket "Done looks like": "the fold accepts an actor naming no team and
  // one naming a team it does not hold. The client's fold likewise."
  test("the fold refuses nothing of an actor's team", () => {
    const st = fold([
      env(1, { actorAdded: { actor: { actorId: "none", name: "N", kind: "ACTOR_KIND_NON_PARTY" } } }),
      env(2, { actorAdded: { actor: { actorId: "unheld", name: "U", kind: "ACTOR_KIND_NON_PARTY", teamId: SUN } } }),
      env(3, { actorTeamChanged: { actorId: "none", teamId: MOON } }),
      env(4, { actorTeamChanged: { actorId: "unheld" } }),
    ]);
    expect(st.Actors["none"]!.teamId).toBe(MOON);
    expect(st.Actors["unheld"]!.teamId).toBe("");
    expect(Object.keys(st.Teams ?? {})).toEqual([]);
  });
});

describe("the commands", () => {
  // Ticket item 5: "`set_actor_team` naming an actor and a team".
  test("setActorTeam names its actor and its team", () => {
    expect(json(setActorTeam("gob", SUN))).toEqual({ setActorTeam: { actorId: "gob", teamId: SUN } });
  });
  // Ticket item 4: "Creating an actor states its team."
  test("addActor carries the team it is given", () => {
    const c = json(addActor("x", "X", 2 as never, TIDE)) as { addActor: { actor: J } };
    expect(c.addActor.actor["teamId"]).toBe(TIDE);
    expect(c.addActor.actor["actorId"]).toBe("x");
  });
});

describe("a DM's or an agent's window", () => {
  // VTT-1296
  test("names each actor's team where it lists actors", () => {
    const onMoon = consoleFor(worldLog(MOON), []);
    const onTide = consoleFor(worldLog(TIDE), []);
    // Every team is listed in both; only gob's team differs between them.
    const row = (root: HTMLElement, name: string) =>
      Array.from(root.querySelectorAll("*")).filter((e) => e.children.length === 0 && (e.textContent ?? "").includes(name) && e.tagName !== "OPTION");
    const gobMoon = row(onMoon, "Grik").map((e) => e.textContent).join("|");
    const gobTide = row(onTide, "Grik").map((e) => e.textContent).join("|");
    expect(gobMoon).toContain(NAMES[MOON]!);
    expect(gobMoon).not.toContain(NAMES[TIDE]!);
    expect(gobTide).toContain(NAMES[TIDE]!);
    expect(gobTide).not.toContain(NAMES[MOON]!);
    const hero = row(onMoon, "Halvard").map((e) => e.textContent).join("|");
    expect(hero).toContain(NAMES[SUN]!);
    expect(hero).not.toContain(NAMES[MOON]!);
    // After a change the window names the new team.
    const changed = consoleFor([...worldLog(MOON), env(6, { actorTeamChanged: { actorId: "gob", teamId: SUN } })], []);
    const gobSun = row(changed, "Grik").map((e) => e.textContent).join("|");
    expect(gobSun).toContain(NAMES[SUN]!);
    expect(gobSun).not.toContain(NAMES[MOON]!);
  });

  // Ticket item 11: "and offers add team, set stance and set an actor's team."
  test("offers setting an actor's team, and sends set_actor_team for that actor and that team", async () => {
    for (const [actor, team] of [["gob", SUN], ["gob", TIDE], ["hero", MOON]] as const) {
      const sent: ClientCommand[] = [];
      const root = consoleFor(worldLog(MOON), sent);
      document.body.replaceChildren(root);
      // The control: a select offering every team by id, beside this actor.
      const selects = Array.from(root.querySelectorAll("select")).filter((s) => {
        const vals = Array.from(s.options).map((o) => o.value);
        return [SUN, MOON, TIDE].every((t) => vals.includes(t)) && s.closest(`[data-actor="${actor}"]`) !== null;
      }) as HTMLSelectElement[];
      expect(selects.length).toBe(1);
      const sel = selects[0]!;
      choose(sel, team);
      const button = sel.closest(`[data-actor="${actor}"]`)!.querySelector("button") as HTMLButtonElement;
      button.click();
      await tick();
      expect(sent.map(json)).toEqual([{ setActorTeam: { actorId: actor, teamId: team } }]);
    }
  });

  // Ticket item 4: "Creating an actor states its team." and, of the rulings,
  // "no actor joins a team unsaid."
  test("the Add actor form sends the team chosen, and none unsaid", async () => {
    const fill = (root: HTMLElement, team: string) => {
      type(root.querySelector('[data-field="actor-id"]') as HTMLInputElement, "newcomer");
      type(root.querySelector('[data-field="actor-name"]') as HTMLInputElement, "New Comer");
      const form = (root.querySelector('[data-field="actor-id"]') as HTMLElement).parentElement!;
      const kind = Array.from(form.querySelectorAll("select")).find((s) => Array.from(s.options).some((o) => o.value === "ACTOR_KIND_NON_PARTY")) as HTMLSelectElement;
      choose(kind, "ACTOR_KIND_NON_PARTY");
      const teams = Array.from(form.querySelectorAll("select")).filter((s) => {
        const vals = Array.from(s.options).map((o) => o.value);
        return [SUN, MOON, TIDE].every((t) => vals.includes(t));
      }) as HTMLSelectElement[];
      expect(teams.length).toBe(1);
      if (team !== "") choose(teams[0]!, team);
      (Array.from(form.querySelectorAll("button")).find((b) => (b.textContent ?? "").trim() === "Add") as HTMLButtonElement).click();
    };
    for (const team of [TIDE, MOON]) {
      const sent: ClientCommand[] = [];
      const root = consoleFor(worldLog(MOON), sent);
      document.body.replaceChildren(root);
      fill(root, team);
      await tick();
      expect(sent.length).toBe(1);
      const c = json(sent[0]!) as { addActor: { actor: J } };
      expect(c.addActor.actor["actorId"]).toBe("newcomer");
      expect(c.addActor.actor["teamId"]).toBe(team);
      expect(c.addActor.actor["kind"]).toBe("ACTOR_KIND_NON_PARTY");
    }
    // No team chosen: whatever the window does, it puts the actor on no team.
    const sent: ClientCommand[] = [];
    const root = consoleFor(worldLog(MOON), sent);
    document.body.replaceChildren(root);
    fill(root, "");
    await tick();
    for (const c of sent.map(json)) {
      const a = (c as { addActor?: { actor: J } }).addActor;
      if (a) expect(a.actor["teamId"] ?? "").toBe("");
    }
  });
});

// A character log as a player's seat is sent it: no TeamAdded, a team only
// when it is the log's own, and ActorTeamChanged naming that team or none.
function seatLog(withTeams: boolean): Envelope[] {
  const t = (team: string) => (withTeams && team !== "" ? { teamId: team } : {});
  const all: [boolean, Envelope][] = [
    [false, env(1, { sessionStarted: { name: "Night one" } })],
    [false, env(2, { sceneCreated: { sceneId: "scn", name: "Yard", gridWidth: 8, gridHeight: 8 } })],
    [false, env(3, { actorAdded: { actor: { actorId: "hero", name: "Halvard", kind: "ACTOR_KIND_PARTY_MEMBER", attributes: { might: 3 }, resources: { hp: { current: 7, max: 9 } }, ...t(SUN) } } })],
    [false, env(4, { actorControlGranted: { actorId: "hero", participantId: "p1", kind: "ACTOR_KIND_PARTY_MEMBER" } })],
    [false, env(5, { actorAdded: { actor: { actorId: "ally", name: "Brannoc", kind: "ACTOR_KIND_PARTY_MEMBER", ...t(SUN) } } })],
    [false, env(6, { actorAdded: { actor: { actorId: "gob", name: "Grik", kind: "ACTOR_KIND_NON_PARTY" } } })],
    [false, env(7, { tokenPlaced: { tokenId: "t-hero", sceneId: "scn", actorId: "hero", position: { x: 1, y: 1 }, name: "Halvard" } })],
    [false, env(8, { tokenPlaced: { tokenId: "t-ally", sceneId: "scn", actorId: "ally", position: { x: 2, y: 1 }, name: "Brannoc" } })],
    [false, env(9, { tokenPlaced: { tokenId: "t-gob", sceneId: "scn", actorId: "gob", position: { x: 3, y: 1 }, name: "a goblin" } })],
    [false, env(10, { narrationAdded: { text: "The yard is quiet." } })],
    [true, env(11, { actorTeamChanged: { actorId: "gob", teamId: SUN } })],
    [true, env(12, { actorTeamChanged: { actorId: "ally" } })],
    [false, env(13, { narrationAdded: { text: "Something has shifted." } })],
    [true, env(14, { actorTeamChanged: { actorId: "hero", teamId: MOON } })],
    [true, env(15, { actorTeamChanged: { actorId: "gob" } })],
    [false, env(16, { tokenMoved: { tokenId: "t-gob", sceneId: "scn", from: { x: 3, y: 1 }, to: { x: 4, y: 1 } } })],
  ];
  return all.filter(([team]) => withTeams || !team).map(([, e]) => e);
}

function recordingContext(calls: string[]) {
  return () => new Proxy({}, {
    get: (_t, prop) => {
      if (prop === "canvas") return { width: 640, height: 480 };
      if (prop === "measureText") return () => ({ width: 10 });
      return (...args: unknown[]) => { calls.push(`${String(prop)}(${args.map((a) => (typeof a === "object" ? "obj" : String(a))).join(",")})`); };
    },
    set: (_t, prop, value) => { calls.push(`${String(prop)}=${String(value)}`); return true; },
  }) as unknown as CanvasRenderingContext2D;
}

function draw(log: Envelope[], role: "player" | "spectator", extra: ViewExtras = {}): { html: string; calls: string[] } {
  const st = fold(log);
  const root = document.createElement("div");
  const calls: string[] = [];
  const extras: ViewExtras = { getContext: recordingContext(calls), ...extra };
  if (role === "player") {
    extras.panel = renderPlayerPanel(st, { participantId: "p1", name: "Pia", role: "player" },
      [], { selectedActorId: "hero", selectedAbilityId: "", doorsArmed: false }, async () => ({ ok: true } as never), () => {});
    extras.onCell = () => {};
  }
  renderSpectator(root, st, log, "open", extras);
  return { html: root.innerHTML, calls };
}

describe("a player's and a spectator's window", () => {
  // VTT-1294
  for (const role of ["player", "spectator"] as const) {
    test(`a ${role}'s window draws a log that carries teams as it draws the same log with every team removed`, () => {
      const withTeams = seatLog(true), without = seatLog(false);
      // The fixture is not degenerate: the two logs fold different teams.
      const st = fold(withTeams);
      expect(st.Actors["hero"]!.teamId).toBe(MOON);
      expect(st.Actors["ally"]!.teamId).toBe("");
      expect(fold(without).Actors["hero"]!.teamId).toBe("");
      expect(withTeams.length).toBe(without.length + 4);

      const a = draw(withTeams, role), b = draw(without, role);
      expect(a.html.length).toBeGreaterThan(200);
      expect(a.html).toContain("The yard is quiet.");
      expect(a.html).toContain("Halvard");
      expect(a.html).toBe(b.html);
      expect(a.calls).toEqual(b.calls);
      for (const word of [SUN, MOON, "team", "Team"]) expect(a.html).not.toContain(word);
    });

    // The app draws the Events panel for a DM and an agent alone (VTT-445).
    test(`an Events panel over a ${role}'s log names no team`, () => {
      const a = draw(seatLog(true), role, { ticker: true });
      expect(a.html).toContain("ticker");
      for (const word of [SUN, MOON]) expect(a.html).not.toContain(word);
    });
  }

  // Mid-log, at every prefix: the window never draws a team change as it arrives.
  // VTT-1294
  test("a player's window draws each prefix of the log as it draws that prefix with its teams removed", () => {
    const flagged = seatLog(true);
    const teamSeqs = new Set([11n, 12n, 14n, 15n]);
    for (let n = 1; n <= flagged.length; n++) {
      const prefix = flagged.slice(0, n);
      const bare = seatLog(false).filter((e) => e.sequence <= prefix[prefix.length - 1]!.sequence);
      expect(prefix.filter((e) => !teamSeqs.has(e.sequence)).length).toBe(bare.length);
      expect(draw(prefix, "player").html).toBe(draw(bare, "player").html);
    }
  });
});
