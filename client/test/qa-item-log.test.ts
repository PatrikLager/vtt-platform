import "./support/dom";
import { describe, expect, test } from "bun:test";
import { fromJson } from "@bufbuild/protobuf";
import { EnvelopeSchema, type Envelope } from "../../contract/gen/ts/vtt/v1/events_pb";
import { fold } from "../src/fold";
import type { CatalogueEntry, FormDef, PlaceDef, Property } from "../src/metadata";
import { renderSpectator, type ViewExtras } from "../src/view/spectator";

// Independent QA of an item's tally and an item chosen in the Events panel and
// the Story, on logs as the DM's holds them and as a player's does.

type Json = Record<string, unknown>;

const FORMS: FormDef[] = [
  {
    key: "zulu", name: "Zulu", description: "", properties: [],
    tally: { name: "Drops", description: "What is left." },
  },
  {
    key: "yankee", name: "Yankee", description: "", properties: [],
    tally: { name: "Sparks", description: "What still glows." },
  },
];
const entry = (id: string, name: string, form: string): CatalogueEntry => ({
  id, name, form, description: "", values: {}, categories: {}, perValue: {},
});
const CATALOGUE = [
  entry("echo", "Echo Flask", "zulu"), entry("hotel", "Hotel Lamp", "yankee"),
  entry("golf", "Golf Rope", "xray"),
];
const place = (key: string, name: string): PlaceDef => ({
  key, name, description: "", forms: ["zulu"], abilities: false, copies: true, states: [],
});
const PROPS: Property[] = [
  { key: "romeo", type: "resource", name: "Romeo Reserve", description: "" },
  { key: "sierra", type: "resource", name: "Sierra Shell", description: "" },
];
const RULES: ViewExtras = {
  catalogue: CATALOGUE, places: [place("mike", "Mike Rack"), place("kilo", "Kilo Hook")],
  forms: FORMS, properties: PROPS,
  abilities: [{ id: "ab-take", name: "Take", maxTargets: 1, usage: { kind: "atWill" } }],
};

const logOf = (...payloads: Json[]): Envelope[] => payloads.map((p, i) =>
  fromJson(EnvelopeSchema, {
    eventId: `e-${i + 1}`, sequence: String(i + 1), sessionId: "s-1", ...p,
  } as never));

interface Window_ {
  events: string[];
  story: string;
}

/** What the window shows: the Events panel's lines oldest first, and the Story. */
function show(log: Json[], dm: boolean, extras: ViewExtras = RULES): Window_ {
  const root = document.createElement("div");
  const envs = logOf(...log);
  renderSpectator(root, fold(envs), envs, "open", { ...extras, ticker: dm, dm });
  return {
    events: Array.from(root.querySelectorAll(".ticker .tick"), (p) => p.textContent ?? "").reverse(),
    story: root.querySelector(".feed")?.textContent ?? "",
  };
}

const LERA: Json = { actorAdded: { actor: {
  actorId: "ac-lera", name: "Lera", kind: "ACTOR_KIND_PARTY_MEMBER",
  references: { r1: { entryId: "echo", place: "mike", state: "lit", tally: 4 } },
  resources: { romeo: { current: 9, max: 9 }, sierra: { current: 3, max: 3 } },
} } };
const BRAM: Json = { actorAdded: { actor: {
  actorId: "ac-bram", name: "Bram", kind: "ACTOR_KIND_PARTY_MEMBER",
} } };

const added = (entryId: string, state: string, tally?: number): Json => ({ referenceAdded: {
  actorId: "ac-lera", referenceId: "r9", reference: {
    entryId, place: "kilo", state, ...(tally === undefined ? {} : { tally }),
  },
} });
const changed = (referenceId: string, state: string, tally?: number): Json => ({
  referenceChanged: {
    actorId: "ac-lera", referenceId, place: "kilo", state,
    ...(tally === undefined ? {} : { tally }),
  },
});

describe("the Events panel's lines of an item", () => {
  // VTT-1509
  test("an added one names the tally after place and state", () => {
    const line = (p: Json, extras = RULES): string => show([LERA, p], true, extras).events[1]!;
    expect(line(added("echo", "lit", 0))).toBe("Lera now holds Echo Flask in Kilo Hook (lit), Drops 0");
    expect(line(added("hotel", "", 12))).toBe("Lera now holds Hotel Lamp in Kilo Hook, Sparks 12");
    expect(line(added("golf", "lit"))).toBe("Lera now holds Golf Rope in Kilo Hook (lit)");
    expect(line(added("echo", "", 5), { ...RULES, forms: undefined }))
      .toBe("Lera now holds Echo Flask in Kilo Hook, tally 5");
  });

  // VTT-1509
  test("a changed one names the tally after place and state", () => {
    const line = (p: Json, extras = RULES): string => show([LERA, p], true, extras).events[1]!;
    const bare = line(changed("r1", "dim"));
    expect(bare.endsWith("in Kilo Hook (dim)")).toBe(true);
    expect(line(changed("r1", "dim", 0))).toBe(`${bare}, Drops 0`);
    expect(line(changed("r1", "", 7)).endsWith("in Kilo Hook, Drops 7")).toBe(true);
    expect(line(changed("r1", "dim", 3), { ...RULES, forms: [] })).toBe(`${bare}, tally 3`);
  });

  // VTT-1509
  test("each line names the tally of the entry its reference held then", () => {
    const { events } = show([
      LERA, added("echo", "", 2), changed("r9", "", 1),
      { referenceRemoved: { actorId: "ac-lera", referenceId: "r9" } },
      added("hotel", "", 8), changed("r9", "", 6),
    ], true);
    expect(events.map((l) => /(Drops|Sparks|tally) \d+/.exec(l)?.[0] ?? ""))
      .toEqual(["", "Drops 2", "Drops 1", "", "Sparks 8", "Sparks 6"]);
  });

  // VTT-1030
  test("a removed one reads the same with a tally as without", () => {
    const gone: Json = { referenceRemoved: { actorId: "ac-lera", referenceId: "r9" } };
    const withOne = show([LERA, added("echo", "lit", 4), gone], true).events[2]!;
    expect(withOne).toBe(show([LERA, added("echo", "lit"), gone], true).events[2]!);
    expect(withOne).toContain("Echo Flask");
    expect(withOne).not.toContain("Drops");
  });

  // VTT-1154
  test("the Story tells none of it, in the DM's window or a player's", () => {
    const log = [
      LERA, added("echo", "lit", 2), changed("r9", "lit", 1),
      { referenceRemoved: { actorId: "ac-lera", referenceId: "r9" } },
    ];
    for (const dm of [true, false]) {
      const { story, events } = show(log, dm);
      for (const word of ["Echo Flask", "Drops", "Kilo Hook"]) expect(story).not.toContain(word);
      expect(events.length).toBe(dm ? log.length : 0);
    }
  });
});

describe("the Events panel's line of a resource", () => {
  const change = (resource: string, more: Json): Json => ({ resourceChanged: {
    actorId: "ac-lera", resource, delta: -2, newValue: resource === "romeo" ? 7 : 1,
    changed: -2, ...more,
  } });
  const line = (p: Json): string => show([LERA, p], true).events[1]!;

  test("it names what it took for, and what it spilled from", () => {
    const plain = [line(change("sierra", {})), line(change("romeo", {}))];
    expect(plain.map((l) => [l.includes("Romeo Reserve"), l.includes("Sierra Shell")]))
      .toEqual([[false, true], [true, false]]);
    const took = line(change("sierra", { bufferOf: "romeo" }));
    const spilled = line(change("romeo", { spilledFrom: "sierra" }));
    for (const l of [took, spilled]) {
      expect([l.includes("Romeo Reserve"), l.includes("Sierra Shell")]).toEqual([true, true]);
    }
    const other = line(change("sierra", { spilledFrom: "romeo" }));
    expect(other).not.toBe(took);
  });
});

// The use, asked and replied to, as the log of everything holds it.
const ITEMS = [
  { referenceId: "r1", entryId: "echo", name: "Echo Flask", place: "mike" },
  { referenceId: "r2", entryId: "hotel", name: "Hotel Lamp", place: "mike" },
];
const soFar = { actorId: "ac-bram", abilityId: "ab-take", targetIds: ["ac-lera"], useId: "us-1" };
const question = {
  ordinal: 1, name: "which", kind: "KIND_ITEM", wording: "Which of them?",
  askedActorId: "ac-bram",
};
const asked: Json = { useAsked: {
  useId: "us-1", soFar, question: { ...question, sheetActorId: "ac-lera", items: ITEMS },
} };
const replied: Json = { useReplied: { useId: "us-1", given: {
  ordinal: 1, name: "which", referenceId: "r1", chosenNames: ["Echo Flask"],
} } };
const used = (more: Json = {}): Json => ({ abilityUsed: {
  ...soFar, outcomeSummary: "done", ...more,
} });
const WHOLE = [LERA, BRAM, asked, replied, used()];

// The same as the log of a character that was not asked holds it.
const CUT = [
  LERA, BRAM, { useAsked: { useId: "us-1", soFar, question } },
  { useReplied: { useId: "us-1", given: { ordinal: 1 } } }, used(),
];

describe("the item chosen", () => {
  test("the Events panel's reply names it", () => {
    const { events } = show(WHOLE, true);
    expect(events[3]).toBe("the reply: Echo Flask");
  });

  test("the Story of a log that holds neither names none of them", () => {
    for (const dm of [false, true]) {
      const { story } = show(CUT, dm);
      expect(story).toContain("Which of them?");
      for (const word of ["Echo Flask", "Hotel Lamp", "Mike Rack", "Drops", "echo", "r1"]) {
        expect([word, story.includes(word)]).toEqual([word, false]);
      }
    }
  });

  test("nor while the question is open", () => {
    const { story } = show(CUT.slice(0, 3), false);
    expect(story).toContain("Which of them?");
    for (const word of ["Echo Flask", "Hotel Lamp"]) expect(story).not.toContain(word);
  });

  test("a log that holds the offer and not the choice names no item as chosen", () => {
    const log = [LERA, BRAM, asked, { useReplied: { useId: "us-1", given: { ordinal: 1 } } }];
    const { events, story } = show(log, true);
    expect(events[3]).not.toContain("Echo Flask");
    const before = show(log.slice(0, 3), true).story.split("Echo Flask").length;
    expect(story.split("Echo Flask").length).toBe(before);
  });
});

describe("a read of the item's tally in a roll", () => {
  const roll = {
    expression: "roll-text", results: [5], sides: [8], total: 8, targetId: "ac-lera",
    operands: [{ scope: "SCOPE_ITEM", kind: "KIND_CURRENT", key: "tally", value: 3 }],
  };
  const log = [LERA, BRAM, used({ rolls: [roll], referenceId: "r1", entryId: "echo" })];

  test("the Events panel writes it, and the Story does not", () => {
    const { events, story } = show(log, true);
    expect(events[2]).toMatch(/(^|[^\w.#])#item\.tally 3($|[^\d])/);
    expect(story).not.toContain("tally");
    expect(show(log, false).story).not.toContain("tally");
  });
});
