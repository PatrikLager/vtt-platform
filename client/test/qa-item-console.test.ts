import "./support/dom";
import { afterEach, describe, expect, test } from "bun:test";
import { toJson } from "@bufbuild/protobuf";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";
import {
  ClientCommandSchema, type ClientCommand, type CommandResult,
} from "../../contract/gen/ts/vtt/v1/commands_pb";
import type { Ability, CatalogueEntry, FormDef, PlaceDef } from "../src/metadata";
import { newState, type Reference, type State } from "../src/state";
import { renderDMConsole } from "../src/view/dm";
import { held, ok, refused, settle } from "./support/answers";

// Independent QA of an item's tally on the DM's console. What is typed outlives
// a test, so each test names characters of its own.

const FORMS: FormDef[] = [
  {
    key: "zulu", name: "Zulu", description: "", properties: [],
    tally: { name: "Drops", description: "What is left." },
  },
  {
    key: "yankee", name: "Yankee", description: "", properties: [],
    tally: { name: "Sparks", description: "What still glows." },
  },
  { key: "xray", name: "Xray", description: "", properties: [] },
];

const entry = (id: string, name: string, form: string): CatalogueEntry => ({
  id, name, form, description: "", values: {}, categories: {}, perValue: {},
});
const CATALOGUE = [
  entry("echo", "Echo", "zulu"), entry("golf", "Golf Rope", "xray"),
  entry("hotel", "Hotel Lamp", "yankee"), entry("india", "India Jar", "whiskey"),
];

const place = (key: string, name: string, abilities = false): PlaceDef => ({
  key, name, abilities, description: "", copies: true, states: [],
  forms: abilities ? [] : ["zulu", "yankee", "xray", "whiskey"],
});
const PLACES = [place("mike", "Mike"), place("kilo", "Kilo Hook"), place("nov", "November", true)];

// The ability shares its id with an entry whose form keeps a tally.
const ABILITIES: Ability[] = [
  { id: "echo", name: "Call Back", maxTargets: 1, usage: { kind: "atWill" } },
  {
    id: "pour", name: "Pour", maxTargets: 1, usage: { kind: "tally", cost: 1 },
    item: { place: "mike", form: "zulu" },
  },
];

const item = (entryId: string, where: string, state = "", tally?: number): Reference =>
  ({ entryId, place: where, state, ...(tally === undefined ? {} : { tally }) });

function table(actors: Record<string, Record<string, Reference>>): State {
  const st = newState();
  for (const [actorId, references] of Object.entries(actors)) {
    st.Actors[actorId] = {
      actorId, name: `Name ${actorId}`, moduleId: "", attributes: {}, resources: {},
      categories: {}, perValue: {}, controllerId: "", controllerIds: [], teamId: "",
      kind: ActorKind.PARTY_MEMBER, references,
    };
  }
  return st;
}

interface Opts {
  forms?: FormDef[] | undefined;
  answer?: CommandResult;
  send?: (c: ClientCommand) => Promise<CommandResult>;
}

function draw(st: State, o: Opts = {}) {
  const sent: ClientCommand[] = [];
  const notices: string[] = [];
  const node = renderDMConsole({
    st, participants: [], adventures: [], maps: [], abilities: ABILITIES,
    catalogue: CATALOGUE, places: PLACES, forms: "forms" in o ? o.forms : FORMS,
    guideFor: async () => null, joinLink: null, roster: null, origin: "",
    refreshSharing: () => {},
    send: (c) => {
      sent.push(c);
      return o.send ? o.send(c) : Promise.resolve(o.answer ?? ok());
    },
    rerender: () => {}, notify: (m) => notices.push(m), confirm: () => true,
    doorsArmed: false, toggleDoors: () => {},
  });
  document.body.replaceChildren(node);
  const who = (a: string) =>
    node.querySelector<HTMLElement>(`.reference-actor[data-actor="${a}"]`)!;
  const row = (a: string, r: string) =>
    who(a).querySelector<HTMLElement>(`[data-reference="${r}"]`)!;
  const of = (a: string, f: string) =>
    who(a).querySelector<HTMLInputElement>(`[data-field="add-reference-${f}:${a}"]`)!;
  const pick = (a: string, f: string) =>
    who(a).querySelector<HTMLSelectElement>(`select.add-reference-${f}`)!;
  return {
    sent, notices,
    label: (a: string, r: string) => row(a, r).querySelector(".reference-label")!.textContent,
    tally: (a: string, r: string) =>
      row(a, r).querySelector<HTMLInputElement>("input.reference-tally"),
    state: (a: string, r: string) =>
      row(a, r).querySelector<HTMLInputElement>("input.reference-state")!,
    move: (a: string, r: string, to: string) => set(row(a, r).querySelector("select")!, to),
    change: async (a: string, r: string) => {
      row(a, r).querySelector<HTMLButtonElement>('[data-action="change-reference"]')!.click();
      await settle();
    },
    of, pick,
    /** The new item's tally field as shown: its label and its value, null while it is not. */
    shown: (a: string): [string, string] | null => {
      const box = of(a, "tally");
      for (let n: HTMLElement | null = box; n; n = n.parentElement) if (n.hidden) return null;
      return [box.closest("label")!.textContent ?? "", box.value];
    },
    choose: (a: string, f: "place" | "entry", v: string) => {
      set(pick(a, f), v);
      expect(pick(a, f).value).toBe(v);
    },
    add: async (a: string) => {
      who(a).querySelector<HTMLButtonElement>('[data-action="add-reference"]')!.click();
      await settle();
    },
  };
}

function set(el: HTMLInputElement | HTMLSelectElement, v: string): void {
  el.value = v;
  el.dispatchEvent(new Event("input", { bubbles: true }));
  el.dispatchEvent(new Event("change", { bubbles: true }));
}

/** Each command sent, as the wire holds it. */
const commands = (sent: ClientCommand[]) => sent.map((c) => {
  const { requestId: _, ...wire } = toJson(ClientCommandSchema, c) as Record<string, unknown>;
  return wire;
});

const stated = (o: Record<string, string | number | undefined>) =>
  Object.fromEntries(Object.entries(o).filter(([, v]) => v !== undefined && v !== ""));

/** What a change of actorId's item is on the wire; no tally key where none is given. */
const changing = (
  actorId: string, referenceId: string, place_: string, state: string, tally?: number,
) => ({ changeReference: stated({ actorId, referenceId, place: place_, state, tally }) });

/** What an addition to actorId's sheet under the id r9 is on the wire. */
const adding = (actorId: string, entryId: string, place_: string, tally?: number) => ({
  addReference: {
    actorId, referenceId: "r9", reference: stated({ entryId, place: place_, tally }),
  },
});
const WORDS = (name: string) =>
  `Give ${name} a value that is a whole number from 0 to 2147483647.`;
const BAD = [
  "", "   ", "-1", "-0.5", "1.5", "2.", "many", "3 left", "1 2", "1e2", "0x10", "--1",
  "2147483648", "99999999999999999999", "Infinity", "NaN", "½", "٣",
];

afterEach(() => document.body.replaceChildren());

describe("a held item's line and field", () => {
  // VTT-1509
  test("the line ends in the tally, and the field holds its present value", () => {
    const d = draw(table({ "qi-line": {
      r: item("echo", "mike", "", 2), s: item("hotel", "kilo", "lit", 0),
    } }));
    expect(d.label("qi-line", "r")).toBe("r: Echo in Mike, Drops 2");
    expect(d.label("qi-line", "s")).toBe("s: Hotel Lamp in Kilo Hook (lit), Sparks 0");
    expect([d.tally("qi-line", "r")?.value, d.tally("qi-line", "s")?.value]).toEqual(["2", "0"]);
  });

  // VTT-1518
  test("an item without a tally, and an ability, have no field and send none", async () => {
    const d = draw(table({ "qi-none": {
      g: item("golf", "mike"), n: item("echo", "nov"),
    } }));
    expect(d.label("qi-none", "g")).toBe("g: Golf Rope in Mike");
    expect(d.label("qi-none", "n")).toBe("n: Call Back in November");
    expect([d.tally("qi-none", "g")?.value, d.tally("qi-none", "n")?.value]).toEqual([undefined, undefined]);
    d.move("qi-none", "g", "kilo");
    await d.change("qi-none", "g");
    await d.change("qi-none", "n");
    expect(commands(d.sent)).toEqual([
      changing("qi-none", "g", "kilo", ""),
      changing("qi-none", "n", "nov", ""),
    ]);
    expect(d.notices).toEqual([]);
  });

  // VTT-1518
  test("an item of a form the window does not know keeps its tally", async () => {
    for (const [i, forms] of [undefined, [], FORMS.slice(1)].entries()) {
      const who = `qi-unknown-${i}`;
      const d = draw(table({ [who]: { r: item("echo", "mike", "", 3) } }), { forms });
      expect(d.label(who, "r")).toBe("r: Echo in Mike, tally 3");
      expect(d.tally(who, "r")?.value).toBe("3");
      d.move(who, "r", "kilo");
      await d.change(who, "r");
      set(d.tally(who, "r")!, "-1");
      await d.change(who, "r");
      expect(commands(d.sent)).toEqual([changing(who, "r", "kilo", "", 3)]);
      expect(d.notices).toEqual([WORDS("tally")]);
    }
  });
});

describe("a change", () => {
  // VTT-1518
  test("sends place, state and tally whole", async () => {
    const d = draw(table({ "qi-whole": { r: item("echo", "mike", "lit", 2) } }));
    d.move("qi-whole", "r", "kilo");
    set(d.state("qi-whole", "r"), "dim");
    set(d.tally("qi-whole", "r")!, "9");
    await d.change("qi-whole", "r");
    expect(commands(d.sent)).toEqual([changing("qi-whole", "r", "kilo", "dim", 9)]);
    expect(d.notices).toEqual([]);
  });

  // VTT-1518
  test("with one of the three touched sends the other two as they are", async () => {
    for (const tally of [0, 2]) {
      const a = `qi-place-${tally}`;
      const d = draw(table({ [a]: { r: item("echo", "mike", "lit", tally) } }));
      d.move(a, "r", "kilo");
      await d.change(a, "r");
      expect(commands(d.sent)).toEqual([changing(a, "r", "kilo", "lit", tally)]);
      const b = `qi-state-${tally}`;
      const e = draw(table({ [b]: { r: item("echo", "mike", "lit", tally) } }));
      set(e.state(b, "r"), "dim");
      await e.change(b, "r");
      expect(commands(e.sent)).toEqual([changing(b, "r", "mike", "dim", tally)]);
      const c = `qi-tally-${tally}`;
      const f = draw(table({ [c]: { r: item("echo", "mike", "lit", tally) } }));
      set(f.tally(c, "r")!, "5");
      await f.change(c, "r");
      expect(commands(f.sent)).toEqual([changing(c, "r", "mike", "lit", 5)]);
    }
  });

  // VTT-1518
  test("0 and the largest number are sent as they are", async () => {
    const d = draw(table({ "qi-ends": { r: item("echo", "mike", "", 2) } }));
    set(d.tally("qi-ends", "r")!, "0");
    await d.change("qi-ends", "r");
    set(d.tally("qi-ends", "r")!, "2147483647");
    await d.change("qi-ends", "r");
    expect(commands(d.sent)).toEqual([
      changing("qi-ends", "r", "mike", "", 0),
      changing("qi-ends", "r", "mike", "", 2147483647),
    ]);
  });

  for (const [i, typed] of BAD.entries()) {
    // VTT-1509
    test(`"${typed}" is refused, sends nothing and stands`, async () => {
      const who = `qi-bad-${i}`;
      const st = table({ [who]: { r: item("hotel", "mike", "", 2) } });
      const d = draw(st);
      set(d.tally(who, "r")!, typed);
      await d.change(who, "r");
      expect([d.sent.length, d.notices]).toEqual([0, [WORDS("Sparks")]]);
      expect(d.tally(who, "r")!.value).toBe(typed);
      expect(draw(st).tally(who, "r")!.value).toBe(typed);
    });
  }

  // VTT-1509
  test("what is typed stands over a repaint, whatever the log has come to hold", async () => {
    const d = draw(table({ "qi-stand": {
      r: item("echo", "mike", "", 2), s: item("echo", "mike", "", 4),
    } }));
    set(d.tally("qi-stand", "r")!, "7");
    const later = table({ "qi-stand": {
      r: item("echo", "mike", "", 1), s: item("echo", "mike", "", 3),
    } });
    const e = draw(later);
    expect([e.tally("qi-stand", "r")!.value, e.tally("qi-stand", "s")!.value]).toEqual(["7", "3"]);
    await e.change("qi-stand", "s");
    await e.change("qi-stand", "r");
    expect(commands(e.sent)).toEqual([
      changing("qi-stand", "s", "mike", "", 3),
      changing("qi-stand", "r", "mike", "", 7),
    ]);
  });

  // VTT-1518
  test("a refusal keeps it, and the ok that follows clears it", async () => {
    const st = table({ "qi-again": { r: item("echo", "mike", "", 2) } });
    const d = draw(st, { answer: refused("Not there.") });
    d.move("qi-again", "r", "kilo");
    set(d.tally("qi-again", "r")!, "0");
    await d.change("qi-again", "r");
    const e = draw(st);
    expect(e.tally("qi-again", "r")!.value).toBe("0");
    await e.change("qi-again", "r");
    const want = changing("qi-again", "r", "kilo", "", 0);
    expect([commands(d.sent), commands(e.sent)]).toEqual([[want], [want]]);
    const after = table({ "qi-again": { r: item("echo", "kilo", "", 1) } });
    expect(draw(after).tally("qi-again", "r")!.value).toBe("1");
  });

  // VTT-1509
  test("it stands while the server has not answered", async () => {
    const st = table({ "qi-wait": { r: item("echo", "mike", "", 2) } });
    const server = held();
    const d = draw(st, { send: server.send });
    set(d.tally("qi-wait", "r")!, "6");
    await d.change("qi-wait", "r");
    expect(draw(st).tally("qi-wait", "r")!.value).toBe("6");
    server.release();
    await settle();
    expect(draw(st).tally("qi-wait", "r")!.value).toBe("2");
  });

  // VTT-1509
  test("two characters holding the same reference id are kept apart", async () => {
    const st = table({
      "qi-one": { r: item("echo", "mike", "", 2) }, "qi-two": { r: item("echo", "mike", "", 5) },
    });
    const d = draw(st);
    set(d.tally("qi-one", "r")!, "8");
    expect(draw(st).tally("qi-two", "r")!.value).toBe("5");
    const e = draw(st);
    set(e.tally("qi-two", "r")!, "9");
    await e.change("qi-one", "r");
    expect(commands(e.sent)).toEqual([changing("qi-one", "r", "mike", "", 8)]);
    const f = draw(st);
    expect([f.tally("qi-one", "r")!.value, f.tally("qi-two", "r")!.value]).toEqual(["2", "9"]);
  });
});

describe("adding an item", () => {
  // VTT-1509
  test("the field comes, empty, with an entry that keeps a tally, and goes with another", () => {
    const a = "qi-add-show";
    const d = draw(table({ [a]: {} }));
    const steps: ["place" | "entry", string, string | null][] = [
      ["entry", "echo", "Drops"], ["entry", "golf", null], ["entry", "hotel", "Sparks"],
      ["place", "mike", "Sparks"], ["entry", "india", null], ["entry", "echo", "Drops"],
      ["place", "kilo", "Drops"], ["place", "nov", null], ["entry", "echo", null],
      ["entry", "pour", null], ["place", "mike", null], ["entry", "echo", "Drops"],
      ["entry", "", null],
    ];
    expect(d.shown(a)).toBeNull();
    for (const [f, v, want] of steps) {
      d.choose(a, f, v);
      const seen = d.shown(a);
      expect([f, v, seen?.[0].trim() ?? null, seen?.[1] ?? null])
        .toEqual([f, v, want, want === null ? null : ""]);
    }
  });

  // VTT-1518
  test("it is sent with the item, 0 as 0", async () => {
    for (const typed of ["0", "12", "2147483647"]) {
      const a = `qi-add-${typed}`;
      const d = draw(table({ [a]: {} }));
      set(d.of(a, "id"), "r9");
      d.choose(a, "place", "mike");
      d.choose(a, "entry", "echo");
      set(d.of(a, "tally"), typed);
      await d.add(a);
      const want = adding(a, "echo", "mike", Number(typed));
      expect(commands(d.sent)).toEqual([want]);
      expect(d.notices).toEqual([]);
    }
  });

  for (const [i, typed] of BAD.entries()) {
    // VTT-1509
    test(`"${typed}" is refused, sends nothing and stands`, async () => {
      const a = `qi-add-bad-${i}`;
      const st = table({ [a]: {} });
      const d = draw(st);
      set(d.of(a, "id"), "r9");
      d.choose(a, "place", "mike");
      d.choose(a, "entry", "echo");
      if (typed !== "") set(d.of(a, "tally"), typed);
      await d.add(a);
      expect([d.sent.length, d.notices]).toEqual([0, [WORDS("Drops")]]);
      const e = draw(st);
      expect([e.shown(a)?.[1], e.of(a, "id").value, e.pick(a, "entry").value])
        .toEqual([typed, "r9", "echo"]);
      set(e.of(a, "tally"), "4");
      await e.add(a);
      expect(commands(e.sent))
        .toEqual([adding(a, "echo", "mike", 4)]);
    });
  }

  // VTT-1518
  test("another entry sends none, whatever was typed before it", async () => {
    for (const [i, [where, what]] of ([
      ["mike", "golf"], ["mike", "india"], ["nov", "echo"], ["nov", "pour"],
    ] as const).entries()) {
      for (const typed of ["6", "many"]) {
        const a = `qi-add-other-${i}-${typed}`;
        const d = draw(table({ [a]: {} }));
        set(d.of(a, "id"), "r9");
        d.choose(a, "place", "mike");
        d.choose(a, "entry", "echo");
        set(d.of(a, "tally"), typed);
        d.choose(a, "place", where);
        d.choose(a, "entry", what);
        await d.add(a);
        expect(commands(d.sent)).toEqual([adding(a, what, where)]);
        expect(d.notices).toEqual([]);
      }
    }
  });

  // VTT-1509
  test("entry and place switched back and forth send what the field shows", async () => {
    const a = "qi-add-forth";
    const d = draw(table({ [a]: {} }));
    set(d.of(a, "id"), "r9");
    d.choose(a, "place", "mike");
    d.choose(a, "entry", "echo");
    set(d.of(a, "tally"), "6");
    for (const [f, v] of [
      ["entry", "golf"], ["place", "nov"], ["entry", "pour"], ["place", "kilo"],
      ["entry", "hotel"], ["entry", "echo"],
    ] as const) d.choose(a, f, v);
    expect(d.shown(a)?.[0].trim()).toBe("Drops");
    set(d.of(a, "tally"), "3");
    d.choose(a, "place", "mike");
    expect(d.shown(a)?.[1]).toBe("3");
    await d.add(a);
    expect(commands(d.sent))
      .toEqual([adding(a, "echo", "mike", 3)]);
  });

  // VTT-1509
  for (const [how, route, name] of [
    ["another entry is chosen", ["hotel"], "Sparks"],
    ["its entry is chosen again", ["golf", "echo"], "Drops"],
  ] as const) {
    test(`the field appears empty when ${how}`, () => {
      const a = `qi-add-leak-${name}`;
      const d = draw(table({ [a]: {} }));
      d.choose(a, "place", "mike");
      d.choose(a, "entry", "echo");
      set(d.of(a, "tally"), "6");
      for (const v of route) d.choose(a, "entry", v);
      expect(d.shown(a)?.map((t) => t.trim())).toEqual([name, ""]);
    });
  }

  // VTT-1509
  test("a refusal keeps it over a repaint, and the ok that follows clears it", async () => {
    const a = "qi-add-again";
    const b = "qi-add-beside";
    const st = table({ [a]: {}, [b]: {} });
    const d = draw(st, { answer: refused("Not there.") });
    for (const [who, n] of [[a, "0"], [b, "8"]] as const) {
      set(d.of(who, "id"), "r9");
      d.choose(who, "place", "mike");
      d.choose(who, "entry", "echo");
      set(d.of(who, "tally"), n);
    }
    await d.add(a);
    const e = draw(st);
    expect([e.shown(a), e.shown(b)].map((s) => s?.[1])).toEqual(["0", "8"]);
    await e.add(a);
    const want = adding(a, "echo", "mike", 0);
    expect([commands(d.sent), commands(e.sent)]).toEqual([[want], [want]]);
    const f = draw(st);
    expect([f.shown(a), f.shown(b)?.[1]]).toEqual([null, "8"]);
    f.choose(a, "entry", "echo");
    expect(f.shown(a)?.[1]).toBe("");
  });
});
