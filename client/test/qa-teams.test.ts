// Independent QA of teams and stances in the client's windows (item 11 of
// the friend-and-foe ticket, for teams and stances only).

import "./support/dom";
import { describe as suite, expect, test } from "bun:test";
import { create } from "@bufbuild/protobuf";
import {
  ActorKind, EnvelopeSchema, Stance, type Envelope,
} from "../../contract/gen/ts/vtt/v1/events_pb";
import type { ClientCommand, CommandResult } from "../../contract/gen/ts/vtt/v1/commands_pb";
import { fold } from "../src/fold";
import type { State } from "../src/state";
import { STANCE_WORDS } from "../src/view/naming";
import { renderSpectator } from "../src/view/spectator";
import { renderPlayerPanel } from "../src/view/player";
import { buildFeed } from "../src/view/feed";
import { sayConsole } from "./support/say";
import { ok, settle } from "./support/answers";

type Toward = { teamId: string; stance: Stance };

function env(seq: number, payload: Envelope["payload"]): Envelope {
  return create(EnvelopeSchema, { sequence: BigInt(seq), eventId: `qatm-${seq}`, payload });
}

function teamAdded(seq: number, teamId: string, name: string, stances: Toward[] = []): Envelope {
  return env(seq, { case: "teamAdded", value: { teamId, name, stances } } as Envelope["payload"]);
}

function stanceChanged(seq: number, teamA: string, teamB: string, stance: Stance): Envelope {
  return env(seq, { case: "stanceChanged", value: { teamA, teamB, stance } } as Envelope["payload"]);
}

// Three teams whose ids are not their names; each pair has a different
// stance: wolves-ravens enemy, wolves-otters allied, ravens-otters neutral.
const WOLVES = { id: "t-wolves", name: "The Wolves" };
const RAVENS = { id: "t-ravens", name: "A Murder of Ravens" };
const OTTERS = { id: "t-otters", name: "Otter Company" };

function threeTeams(from = 1): Envelope[] {
  return [
    teamAdded(from, WOLVES.id, WOLVES.name),
    teamAdded(from + 1, RAVENS.id, RAVENS.name, [{ teamId: WOLVES.id, stance: Stance.ENEMY }]),
    teamAdded(from + 2, OTTERS.id, OTTERS.name, [
      { teamId: WOLVES.id, stance: Stance.ALLIED }, { teamId: RAVENS.id, stance: Stance.NEUTRAL },
    ]),
  ];
}

interface Sent { log: ClientCommand[]; send: (c: ClientCommand) => Promise<CommandResult> }
function recorder(): Sent {
  const log: ClientCommand[] = [];
  return { log, send: async (c) => { log.push(c); return ok(); } };
}

/** The row of the DM console that shows the stance of teams a and b. */
function pairRow(node: HTMLElement, a: { name: string }, b: { name: string }): HTMLElement {
  const rows = Array.from(node.querySelectorAll<HTMLElement>(".stance-row"))
    .filter((r) => (r.textContent ?? "").includes(a.name) && (r.textContent ?? "").includes(b.name));
  expect(rows.length).toBe(1);
  return rows[0]!;
}

/** The stance word a pair's row shows as the pair's present stance. */
function shownStance(row: HTMLElement): string {
  const choice = row.querySelector<HTMLSelectElement>("select");
  if (choice) return choice.selectedOptions[0]?.textContent ?? "";
  return row.textContent ?? "";
}

function choose(select: HTMLSelectElement, word: string): void {
  const option = Array.from(select.options).find((o) => o.textContent === word);
  expect(option).toBeDefined();
  select.value = option!.value;
  select.dispatchEvent(new Event("change"));
  select.dispatchEvent(new Event("input"));
}

function type(box: HTMLInputElement, text: string): void {
  box.value = text;
  box.dispatchEvent(new Event("input"));
  box.dispatchEvent(new Event("change"));
}

suite("a DM's window lists the teams and the stance of each pair", () => {
  // VTT-1295
  test("QATM each team the fold holds is listed by its name", () => {
    const node = sayConsole(fold(threeTeams()), async () => ok(), () => {});
    const listed = Array.from(node.querySelectorAll(".team")).map((e) => e.textContent);
    expect(listed.sort()).toEqual([RAVENS.name, OTTERS.name, WOLVES.name].sort());
  });

  // VTT-1295
  test("QATM a console over a fold with no team lists none and shows no pair", () => {
    const node = sayConsole(fold([]), async () => ok(), () => {});
    expect(node.querySelectorAll(".team").length).toBe(0);
    expect(node.querySelectorAll(".stance-row").length).toBe(0);
  });

  // VTT-1295
  test("QATM each pair of teams is shown once, with the stance the fold holds for it", () => {
    const node = sayConsole(fold(threeTeams()), async () => ok(), () => {});
    expect(node.querySelectorAll(".stance-row").length).toBe(3);
    expect(shownStance(pairRow(node, WOLVES, RAVENS))).toBe(STANCE_WORDS[Stance.ENEMY]);
    expect(shownStance(pairRow(node, WOLVES, OTTERS))).toBe(STANCE_WORDS[Stance.ALLIED]);
    expect(shownStance(pairRow(node, RAVENS, OTTERS))).toBe(STANCE_WORDS[Stance.NEUTRAL]);
    // Three stances, three different words: a row cannot pass on another's.
    expect(new Set([STANCE_WORDS[Stance.ENEMY], STANCE_WORDS[Stance.ALLIED], STANCE_WORDS[Stance.NEUTRAL]]).size).toBe(3);
  });

  // VTT-1295
  test("QATM a changed stance is the one shown, whichever team the change named first", () => {
    const log = [...threeTeams(), stanceChanged(4, OTTERS.id, WOLVES.id, Stance.ENEMY), stanceChanged(5, WOLVES.id, RAVENS.id, Stance.NEUTRAL)];
    const node = sayConsole(fold(log), async () => ok(), () => {});
    expect(node.querySelectorAll(".stance-row").length).toBe(3);
    expect(shownStance(pairRow(node, WOLVES, OTTERS))).toBe(STANCE_WORDS[Stance.ENEMY]);
    expect(shownStance(pairRow(node, WOLVES, RAVENS))).toBe(STANCE_WORDS[Stance.NEUTRAL]);
    expect(shownStance(pairRow(node, RAVENS, OTTERS))).toBe(STANCE_WORDS[Stance.NEUTRAL]);
  });

  // VTT-1295
  test("QATM two teams of one name are both listed", () => {
    const log = [
      teamAdded(1, "t-a", "Twins"),
      teamAdded(2, "t-b", "Twins", [{ teamId: "t-a", stance: Stance.ALLIED }]),
    ];
    const node = sayConsole(fold(log), async () => ok(), () => {});
    expect(node.querySelectorAll(".team").length).toBe(2);
    expect(node.querySelectorAll(".stance-row").length).toBe(1);
  });
});

suite("a DM's window offers add team and set stance", () => {
  // VTT-1295
  test("QATM set stance sends a set_stance naming the row's two teams and the stance chosen", async () => {
    const sent = recorder();
    const node = sayConsole(fold(threeTeams()), sent.send, () => {});
    const row = pairRow(node, RAVENS, OTTERS);
    choose(row.querySelector<HTMLSelectElement>("select")!, STANCE_WORDS[Stance.ALLIED]);
    row.querySelector<HTMLButtonElement>("button")!.click();
    await settle();
    expect(sent.log.length).toBe(1);
    const c = sent.log[0]!.command;
    expect(c.case).toBe("setStance");
    if (c.case !== "setStance") return;
    expect([c.value.teamA, c.value.teamB].sort()).toEqual([OTTERS.id, RAVENS.id].sort());
    expect(c.value.stance).toBe(Stance.ALLIED);
  });

  // VTT-1295
  test("QATM each stance of the three can be set, on a pair that has another", async () => {
    for (const to of [Stance.NEUTRAL, Stance.ALLIED]) {
      const sent = recorder();
      const node = sayConsole(fold(threeTeams()), sent.send, () => {});
      const row = pairRow(node, WOLVES, RAVENS);
      choose(row.querySelector<HTMLSelectElement>("select")!, STANCE_WORDS[to]);
      row.querySelector<HTMLButtonElement>("button")!.click();
      await settle();
      expect(sent.log.length).toBe(1);
      const c = sent.log[0]!.command;
      expect(c.case).toBe("setStance");
      if (c.case !== "setStance") return;
      expect([c.value.teamA, c.value.teamB].sort()).toEqual([RAVENS.id, WOLVES.id].sort());
      expect(c.value.stance).toBe(to);
    }
  });

  // VTT-1295
  test("QATM add team sends an add_team naming the id, the name and a stance toward every team held", async () => {
    const sent = recorder();
    const node = sayConsole(fold(threeTeams()), sent.send, () => {});
    type(node.querySelector<HTMLInputElement>('[data-field="add-team-id"]')!, "t-bears");
    type(node.querySelector<HTMLInputElement>('[data-field="add-team-name"]')!, "Bear Clan");
    const towards = Array.from(node.querySelectorAll<HTMLSelectElement>("select.add-team-toward"));
    expect(towards.length).toBe(3);
    const chosen: Record<string, Stance> = { [WOLVES.name]: Stance.NEUTRAL, [RAVENS.name]: Stance.ALLIED, [OTTERS.name]: Stance.ENEMY };
    for (const sel of towards) {
      const team = [WOLVES, RAVENS, OTTERS].find((t) => (sel.textContent ?? "").includes(t.name));
      expect(team).toBeDefined();
      choose(sel, STANCE_WORDS[chosen[team!.name]!]);
    }
    node.querySelector<HTMLButtonElement>('[data-action="add-team"]')!.click();
    await settle();
    expect(sent.log.length).toBe(1);
    const c = sent.log[0]!.command;
    expect(c.case).toBe("addTeam");
    if (c.case !== "addTeam") return;
    expect(c.value.teamId).toBe("t-bears");
    expect(c.value.name).toBe("Bear Clan");
    const got = Object.fromEntries(c.value.stances.map((s) => [s.teamId, s.stance]));
    expect(c.value.stances.length).toBe(3);
    expect(got).toEqual({ [WOLVES.id]: Stance.NEUTRAL, [RAVENS.id]: Stance.ALLIED, [OTTERS.id]: Stance.ENEMY });
  });

  // VTT-1295
  test("QATM the first team of a campaign is added naming no stance", async () => {
    const sent = recorder();
    const node = sayConsole(fold([]), sent.send, () => {});
    expect(node.querySelectorAll("select.add-team-toward").length).toBe(0);
    type(node.querySelector<HTMLInputElement>('[data-field="add-team-id"]')!, "t-wolves");
    type(node.querySelector<HTMLInputElement>('[data-field="add-team-name"]')!, "The Wolves");
    node.querySelector<HTMLButtonElement>('[data-action="add-team"]')!.click();
    await settle();
    expect(sent.log.length).toBe(1);
    const c = sent.log[0]!.command;
    expect(c.case).toBe("addTeam");
    if (c.case !== "addTeam") return;
    expect(c.value.teamId).toBe("t-wolves");
    expect(c.value.name).toBe("The Wolves");
    expect(c.value.stances.length).toBe(0);
  });

  // VTT-1256
  test("QATM add team states no stance the DM did not choose", async () => {
    // Ticket: "How two teams stand must be stated. There is no stance by default."
    const sent = recorder();
    const node = sayConsole(fold(threeTeams()), sent.send, () => {});
    type(node.querySelector<HTMLInputElement>('[data-field="add-team-id"]')!, "t-bears");
    type(node.querySelector<HTMLInputElement>('[data-field="add-team-name"]')!, "Bear Clan");
    for (const sel of Array.from(node.querySelectorAll<HTMLSelectElement>("select.add-team-toward"))) {
      if ((sel.textContent ?? "").includes(OTTERS.name)) continue;
      choose(sel, STANCE_WORDS[Stance.ENEMY]);
    }
    node.querySelector<HTMLButtonElement>('[data-action="add-team"]')!.click();
    await settle();
    for (const cmd of sent.log) {
      if (cmd.command.case !== "addTeam") continue;
      const toward = cmd.command.value.stances.filter((s) => s.teamId === OTTERS.id && s.stance !== Stance.UNSPECIFIED);
      expect(toward).toEqual([]);
    }
  });
});

// ---- a player's and a spectator's window ----

const ME_PLAYER = { participantId: "p-pia", name: "Pia", role: "player" as const };

/** A table a player sits at: a scene, their party member on it, a creature, a story. */
function tableLog(): Envelope[] {
  return [
    env(1, { case: "sceneCreated", value: { sceneId: "yard", name: "The Yard", gridWidth: 6, gridHeight: 5 } } as Envelope["payload"]),
    env(2, { case: "actorAdded", value: { actor: { actorId: "hero", name: "Hero", kind: ActorKind.PARTY_MEMBER } } } as Envelope["payload"]),
    env(3, { case: "actorControlGranted", value: { actorId: "hero", participantId: "p-pia", kind: ActorKind.PARTY_MEMBER } } as Envelope["payload"]),
    env(4, { case: "actorAdded", value: { actor: { actorId: "rat", name: "Rat", kind: ActorKind.NON_PARTY } } } as Envelope["payload"]),
    env(5, { case: "tokenPlaced", value: { tokenId: "tok-hero", sceneId: "yard", actorId: "hero", position: { x: 1, y: 1 }, name: "Hero" } } as Envelope["payload"]),
    env(6, { case: "tokenPlaced", value: { tokenId: "tok-rat", sceneId: "yard", actorId: "rat", position: { x: 3, y: 2 }, name: "A rat" } } as Envelope["payload"]),
    env(7, { case: "narrationAdded", value: { text: "The bell rings." } } as Envelope["payload"]),
    env(11, { case: "tokenMoved", value: { tokenId: "tok-hero", sceneId: "yard", from: { x: 1, y: 1 }, to: { x: 2, y: 1 } } } as Envelope["payload"]),
    env(14, { case: "narrationAdded", value: { text: "The rat bolts." } } as Envelope["payload"]),
  ];
}

/** The same log, carrying teams and stances among its entries. */
function tableLogWithTeams(): Envelope[] {
  const teams = [
    ...threeTeams(8),
    stanceChanged(12, OTTERS.id, WOLVES.id, Stance.ENEMY),
    stanceChanged(13, WOLVES.id, RAVENS.id, Stance.NEUTRAL),
  ];
  return [...tableLog(), ...teams].sort((a, b) => Number(a.sequence - b.sequence));
}

/** A 2D context that records every call and assignment made on it. */
function recordingContext(calls: string[]): CanvasRenderingContext2D {
  const target: Record<string, unknown> = {};
  return new Proxy(target, {
    get(_t, prop) {
      if (typeof prop !== "string") return undefined;
      if (prop === "canvas") return { width: 640, height: 480 };
      if (prop in target) return target[prop];
      return (...args: unknown[]) => {
        calls.push(`${prop}(${args.map((a) => (typeof a === "object" ? "obj" : String(a))).join(",")})`);
        if (prop === "measureText") return { width: 10 };
        return undefined;
      };
    },
    set(_t, prop, value) {
      if (typeof prop === "string") {
        target[prop] = value;
        calls.push(`${prop}=${typeof value === "object" ? "obj" : String(value)}`);
      }
      return true;
    },
  }) as unknown as CanvasRenderingContext2D;
}

function drawn(st: State, log: Envelope[], panel: boolean): { html: string; board: string[] } {
  const root = document.createElement("div");
  const board: string[] = [];
  const extras = {
    getContext: () => recordingContext(board),
    ...(panel
      ? { panel: renderPlayerPanel(st, ME_PLAYER, [], { selectedActorId: "hero", selectedAbilityId: "", doorsArmed: false }, async () => ok(), () => {}) }
      : {}),
  };
  renderSpectator(root, st, log, "connected", extras);
  return { html: root.innerHTML, board };
}

suite("a player's and a spectator's window draws nothing of a team", () => {
  // VTT-1488
  test("QATM the fixture is not degenerate: the two logs differ, and the fold of one holds teams", () => {
    expect(tableLogWithTeams().length).toBe(tableLog().length + 5);
    expect(Object.keys(fold(tableLogWithTeams()).Teams ?? {}).length).toBe(3);
    expect(Object.keys(fold(tableLog()).Teams ?? {}).length).toBe(0);
  });

  // VTT-1488
  test("QATM a spectator's window draws a log that carries teams as it draws the log without them", () => {
    const withTeams = tableLogWithTeams();
    const without = tableLog();
    const a = drawn(fold(withTeams), withTeams, false);
    const b = drawn(fold(without), without, false);
    expect(b.html).toContain("The rat bolts.");
    expect(a.html).toBe(b.html);
    expect(b.board.length).toBeGreaterThan(0);
    expect(a.board).toEqual(b.board);
    for (const word of [WOLVES.name, RAVENS.name, OTTERS.name, WOLVES.id, RAVENS.id, OTTERS.id]) {
      expect(a.html).not.toContain(word);
    }
  });

  // VTT-1488
  test("QATM a player's window, panel included, draws a log that carries teams as it draws the log without them", () => {
    const withTeams = tableLogWithTeams();
    const without = tableLog();
    const a = drawn(fold(withTeams), withTeams, true);
    const b = drawn(fold(without), without, true);
    expect(b.html).toContain("Hero");
    expect(a.html).toBe(b.html);
    expect(a.board).toEqual(b.board);
    for (const word of [WOLVES.name, RAVENS.name, OTTERS.name, WOLVES.id, RAVENS.id, OTTERS.id]) {
      expect(a.html).not.toContain(word);
    }
  });

  // VTT-1488
  test("QATM a player's panel over a fold that holds teams is the panel over the fold without them", () => {
    const panel = (log: Envelope[]) =>
      renderPlayerPanel(fold(log), ME_PLAYER, [], { selectedActorId: "hero", selectedAbilityId: "", doorsArmed: false }, async () => ok(), () => {}).outerHTML;
    const a = panel(tableLogWithTeams());
    expect(a).toContain("Hero");
    expect(a).toBe(panel(tableLog()));
  });

  // VTT-1488
  test("QATM the Story of a log that carries teams holds the narrations of the log without them", () => {
    const story = (log: Envelope[]) => buildFeed(log).flatMap((e) => e.narrations.map((n) => `${n.seq}:${n.text}`));
    expect(story(tableLog())).toEqual(["7:The bell rings.", "14:The rat bolts."]);
    expect(story(tableLogWithTeams())).toEqual(story(tableLog()));
  });
});
