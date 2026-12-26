import { test, expect } from "bun:test";
import "./support/dom";
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import {
  ActorKind,
  EnvelopeSchema,
  type AbilityUsedSchema,
  type Envelope,
} from "../../contract/gen/ts/vtt/v1/events_pb";
import { fold } from "../src/fold";
import type { Ability } from "../src/metadata";
import { describe, renderSpectator } from "../src/view/spectator";
import { namer, sheetNews } from "../src/view/naming";

type Payload = NonNullable<MessageInitShape<typeof EnvelopeSchema>["payload"]>;
type Use = MessageInitShape<typeof AbilityUsedSchema>;

const ID = "goblin-scimitar";
const NAME = "Scimitar Slash";
const GENERIC = "an ability";
const COMPARED = "17";

function env(seq: number, payload: Payload): Envelope {
  return create(EnvelopeSchema, { eventId: `e${seq}`, sequence: BigInt(seq), payload });
}

function ability(name: string): Ability {
  return { id: ID, name, maxTargets: 1, usage: { kind: "atWill" } };
}

const OTHER: Ability = { id: "healing-word", name: "Healing Word", maxTargets: 1, usage: { kind: "atWill" } };
const UNHELD: Ability[] = [OTHER];
const NAMED: Ability[] = [OTHER, ability(NAME)];
const NAMELESS: Ability[] = [OTHER, ability("")];

const ONE: Use = {
  actorId: "act-gob",
  abilityId: ID,
  targetIds: ["act-hero"],
  outcomes: [{ targetId: "act-hero", result: "hit", total: 23 }],
  outcomeSummary: `against ${COMPARED}`,
};
const BARE: Use = { actorId: "act-gob", abilityId: ID, targetIds: ["act-hero"] };
const TWO: Use = {
  actorId: "act-gob",
  abilityId: ID,
  targetIds: ["act-hero", "act-mage"],
  outcomes: [
    { targetId: "act-hero", result: "hit", total: 23 },
    { targetId: "act-mage", result: "miss", total: 9 },
  ],
};

function logWith(use: Use): Envelope[] {
  return [
    env(1, { case: "sceneCreated", value: { sceneId: "s1", name: "Cave", gridWidth: 5, gridHeight: 5 } }),
    env(2, { case: "actorAdded", value: { actor: { actorId: "act-hero", name: "Tobias", kind: ActorKind.PARTY_MEMBER } } }),
    env(3, { case: "actorAdded", value: { actor: { actorId: "act-mage", name: "Miranda", kind: ActorKind.PARTY_MEMBER } } }),
    env(4, { case: "actorAdded", value: { actor: { actorId: "act-gob", name: "Goblin Cutter", kind: ActorKind.NON_PARTY } } }),
    env(5, { case: "tokenPlaced", value: { tokenId: "tok-hero", sceneId: "s1", actorId: "act-hero", position: { x: 1, y: 1 }, name: "Tobbe" } }),
    env(6, { case: "tokenPlaced", value: { tokenId: "tok-mage", sceneId: "s1", actorId: "act-mage", position: { x: 1, y: 3 }, name: "Mira" } }),
    env(7, { case: "tokenPlaced", value: { tokenId: "tok-gob", sceneId: "s1", actorId: "act-gob", position: { x: 2, y: 1 } } }),
    env(8, { case: "abilityUsed", value: use }),
  ];
}

interface Window {
  story: string[];
  events: string[];
  storyText: string;
  eventsText: string;
  hasEvents: boolean;
}

function windowOf(use: Use, dm: boolean, abilities: Ability[] | undefined): Window {
  const log = logWith(use);
  const root = document.createElement("div");
  renderSpectator(root, fold(log), log, "open", { dm, ticker: dm, abilities });
  const feed = root.querySelector("section.feed");
  const ticker = root.querySelector("section.ticker");
  const lines = (el: Element | null, sel: string): string[] =>
    el === null ? [] : Array.from(el.querySelectorAll(sel)).map((p) => p.textContent ?? "");
  return {
    story: lines(feed, "p.mechanical").filter((l) => l.includes(" used ")),
    events: lines(ticker, "p.tick").filter((l) => l.includes(" used ")),
    storyText: feed?.textContent ?? "",
    eventsText: ticker?.textContent ?? "",
    hasEvents: ticker !== null,
  };
}

// VTT-1230
test("a player's Story writes an unheld ability's use with outcomes as an ability", () => {
  const w = windowOf(ONE, false, UNHELD);
  expect(w.story).toEqual([`a creature used ${GENERIC} on Tobbe: hit, rolled 23`]);
  expect(w.hasEvents).toBe(false);
});

// VTT-1230
test("a DM's Story and Events panel write an unheld ability's use with outcomes as an ability", () => {
  const w = windowOf(ONE, true, UNHELD);
  expect(w.story).toEqual([`Goblin Cutter used ${GENERIC} on Tobias: hit, rolled 23`]);
  expect(w.events).toEqual([`Goblin Cutter used ${GENERIC} on Tobias: hit, rolled 23`]);
});

// VTT-1230
test("a player's Story writes an unheld ability's use without outcomes as an ability", () => {
  const w = windowOf(BARE, false, UNHELD);
  expect(w.story).toEqual([`a creature used ${GENERIC} on Tobbe`]);
});

// VTT-1230
test("a DM's Story and Events panel write an unheld ability's use without outcomes as an ability", () => {
  const w = windowOf(BARE, true, UNHELD);
  expect(w.story).toEqual([`Goblin Cutter used ${GENERIC} on Tobias`]);
  expect(w.events).toEqual([`Goblin Cutter used ${GENERIC} on Tobias`]);
});

// VTT-1230
test("a window that has read an empty list or no list writes an ability", () => {
  for (const dm of [false, true]) {
    for (const list of [[] as Ability[], undefined]) {
      const w = windowOf(ONE, dm, list);
      expect(w.story).toHaveLength(1);
      expect(w.story[0]).toContain(` used ${GENERIC} on `);
      expect(w.storyText).not.toContain(ID);
      expect(w.eventsText).not.toContain(ID);
    }
  }
});

// VTT-1230
test("a player's Story holds an unheld ability's id nowhere", () => {
  for (const use of [ONE, BARE, TWO]) {
    const w = windowOf(use, false, UNHELD);
    expect(w.story).toHaveLength(1);
    expect(w.storyText).not.toContain(ID);
  }
});

// VTT-1230
test("a DM's Story and Events panel hold an unheld ability's id nowhere", () => {
  for (const use of [ONE, BARE, TWO]) {
    const w = windowOf(use, true, UNHELD);
    expect(w.story).toHaveLength(1);
    expect(w.events).toHaveLength(1);
    expect(w.storyText).not.toContain(ID);
    expect(w.eventsText).not.toContain(ID);
  }
});

// VTT-1231
test("a held ability with a name is written by that name in the Story and the Events panel", () => {
  const p = windowOf(ONE, false, NAMED);
  expect(p.story).toEqual([`a creature used ${NAME} on Tobbe: hit, rolled 23`]);
  const d = windowOf(ONE, true, NAMED);
  expect(d.story).toEqual([`Goblin Cutter used ${NAME} on Tobias: hit, rolled 23`]);
  expect(d.events).toEqual([`Goblin Cutter used ${NAME} on Tobias: hit, rolled 23`]);
  expect(windowOf(BARE, false, NAMED).story).toEqual([`a creature used ${NAME} on Tobbe`]);
});

// VTT-1231
test("a held ability with an empty name is written by its id in the Story and the Events panel", () => {
  const p = windowOf(ONE, false, NAMELESS);
  expect(p.story).toEqual([`a creature used ${ID} on Tobbe: hit, rolled 23`]);
  const d = windowOf(ONE, true, NAMELESS);
  expect(d.story).toEqual([`Goblin Cutter used ${ID} on Tobias: hit, rolled 23`]);
  expect(d.events).toEqual([`Goblin Cutter used ${ID} on Tobias: hit, rolled 23`]);
  expect(windowOf(BARE, true, NAMELESS).events).toEqual([`Goblin Cutter used ${ID} on Tobias`]);
});

// VTT-1232
test("a use with two outcomes names each target with its result and roll total", () => {
  const [p] = windowOf(TWO, false, UNHELD).story;
  expect(p).toStartWith(`a creature used ${GENERIC} on `);
  for (const part of ["Tobbe", "Mira", "hit", "rolled 23", "miss", "rolled 9"]) {
    expect(p).toContain(part);
  }
  const d = windowOf(TWO, true, UNHELD);
  for (const line of [d.story[0], d.events[0]]) {
    expect(line).toStartWith(`Goblin Cutter used ${GENERIC} on `);
    for (const part of ["Tobias", "Miranda", "hit", "rolled 23", "miss", "rolled 9"]) {
      expect(line).toContain(part);
    }
  }
});

// VTT-1232
test("a use's line never shows the total the roll was compared with", () => {
  for (const list of [UNHELD, NAMED, NAMELESS]) {
    for (const dm of [false, true]) {
      const w = windowOf(ONE, dm, list);
      expect(w.story).toHaveLength(1);
      expect(w.story[0]).toContain("rolled 23");
      expect(w.story[0]).not.toContain(COMPARED);
      for (const line of w.events) expect(line).not.toContain(COMPARED);
    }
  }
});

// VTT-1230, VTT-1231
test("describe writes an ability by what the namer's lists hold", () => {
  const log = logWith(ONE);
  const use = log[log.length - 1];
  if (use === undefined) throw new Error("no use");
  const st = fold(log);
  expect(describe(use, namer(st, log, true, UNHELD))).toBe(`Goblin Cutter used ${GENERIC} on Tobias: hit, rolled 23`);
  expect(describe(use, namer(st, log, false, UNHELD))).toBe(`a creature used ${GENERIC} on Tobbe: hit, rolled 23`);
  expect(describe(use, namer(st, log, false, NAMED))).toBe(`a creature used ${NAME} on Tobbe: hit, rolled 23`);
  expect(describe(use, namer(st, log, false, NAMELESS))).toBe(`a creature used ${ID} on Tobbe: hit, rolled 23`);
});

// VTT-1230, VTT-1231
test("the namer says whether a list holds an ability", () => {
  const log = logWith(ONE);
  const st = fold(log);
  for (const dm of [false, true]) {
    expect(namer(st, log, dm, UNHELD).knowsAbility(ID)).toBe(false);
    expect(namer(st, log, dm, []).knowsAbility(ID)).toBe(false);
    expect(namer(st, log, dm, undefined).knowsAbility(ID)).toBe(false);
    expect(namer(st, log, dm, NAMED).knowsAbility(ID)).toBe(true);
    expect(namer(st, log, dm, NAMELESS).knowsAbility(ID)).toBe(true);
    expect(namer(st, log, dm, NAMED).ability(ID)).toBe(NAME);
    expect(namer(st, log, dm, NAMELESS).ability(ID)).toBe(ID);
  }
});

// VTT-1231
test("the toast names an unheld ability by its id", () => {
  const given = sheetNews([{ actorId: "act-hero", name: "Tobbe", given: [ID], taken: [] }], UNHELD);
  expect(given).toContain(ID);
  expect(given).not.toContain(GENERIC);
  const taken = sheetNews([{ actorId: "act-hero", name: "Tobbe", given: [], taken: [ID] }], []);
  expect(taken).toContain(ID);
  expect(taken).not.toContain(GENERIC);
});

// VTT-1231
test("the toast names a held ability by its display name, else its id", () => {
  const named = sheetNews([{ actorId: "act-hero", name: "Tobbe", given: [ID], taken: [] }], NAMED);
  expect(named).toContain(NAME);
  expect(named).not.toContain(ID);
  const nameless = sheetNews([{ actorId: "act-hero", name: "Tobbe", given: [], taken: [ID] }], NAMELESS);
  expect(nameless).toContain(ID);
});
