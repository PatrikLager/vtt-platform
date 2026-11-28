import "./support/dom";
import { test, expect, afterEach } from "bun:test";
import { create } from "@bufbuild/protobuf";
import {
  moveCommandFor, playerClickFor, renderPlayerPanel, type PanelLayout, type PlayerUIState, type Switcher,
} from "../src/view/player";
import { newState, type Actor, type Reference, type State } from "../src/state";
import type { Ability, CatalogueEntry, ConditionDef, Me, PlaceDef, Property, SheetPage } from "../src/metadata";
import { CommandResultSchema, type ClientCommand, type UseAbility } from "../../contract/gen/ts/vtt/v1/commands_pb";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";

const DASH = ` ${String.fromCharCode(0x2014)} `;

const MIKE: PlaceDef = {
  key: "mike", name: "The Mike", description: "", forms: ["zulu", "yankee"], abilities: false, copies: true,
  states: [],
};
const KILO: PlaceDef = {
  key: "kilo", name: "", description: "", forms: ["yankee"], abilities: false, copies: true, states: [],
};
const NOVEMBER: PlaceDef = {
  key: "november", name: "The November", description: "", forms: [], abilities: true, copies: true, states: [],
};

const ECHO: CatalogueEntry = {
  id: "echo", name: "The Echo", description: "", form: "zulu", values: { quebec: 5, romeo: 2 },
};
const FOXTROT: CatalogueEntry = {
  id: "foxtrot", name: "", description: "", form: "zulu", values: { quebec: 9, romeo: 4 },
};
const DELTA: CatalogueEntry = {
  id: "delta", name: "The Delta", description: "", form: "yankee", values: { romeo: 6 },
};

const GOLF: Ability = {
  id: "golf", name: "The Golf", rangeFrom: "romeo", maxTargets: 1, usage: { kind: "atWill" },
  item: { place: "mike", form: "zulu" },
};
const HOTEL: Ability = { id: "hotel", name: "", range: 3, maxTargets: 1, usage: { kind: "atWill" } };
const JULIET: Ability = {
  id: "juliet", name: "", range: 1, maxTargets: 1, usage: { kind: "resource", resource: "quebec", cost: 1 },
  item: { place: "mike", form: "yankee" },
};
const LIST: Ability[] = [JULIET, HOTEL, GOLF];

const WINDOW: PanelLayout = { catalogue: [DELTA, FOXTROT, ECHO], places: [MIKE, KILO, NOVEMBER] };

const PROPS: Property[] = [
  { key: "romeo", type: "number", name: "Romeo Grip", description: "" },
  { key: "quebec", type: "resource", name: "Quebec Pool", description: "" },
];

const PLAYER: Me = { participantId: "p-pia", name: "Pia", role: "player" };
const DM: Me = { participantId: "p-dee", name: "Dee", role: "dm" };
const AGENT: Me = { participantId: "p-ace", name: "Ace", role: "agent" };
const WINDOWS: Me[] = [PLAYER, DM, AGENT];
const SWITCH: Switcher = { actors: [{ actorId: "act-ada", name: "Ada" }], onSwitch: () => {} };

const ref = (entryId: string, place: string): Reference => ({ entryId, place, state: "" });

// Keep these out of byte order: r-zed before r-alpha, r-mid before r-beta.
function sheetRefs(...held: string[]): Record<string, Reference> {
  const r: Record<string, Reference> = {};
  r["r-zed"] = ref("echo", "mike");
  for (const id of held) r[`n-${id}`] = ref(id, "november");
  r["r-mid"] = ref("delta", "mike");
  r["r-odd"] = ref("hotel", "mike");
  r["r-alpha"] = ref("foxtrot", "mike");
  r["r-kilo"] = ref("delta", "kilo");
  r["r-beta"] = ref("delta", "mike");
  return r;
}

function actor(id: string, name: string, controllers: string[], references: Record<string, Reference>,
  abilityIds: string[], kind: ActorKind = ActorKind.PARTY_MEMBER): Actor {
  return {
    actorId: id, name, moduleId: "", attributes: { romeo: 7 }, resources: { quebec: { current: 3, max: 5 } },
    controllerId: controllers[0] ?? "", controllerIds: [...controllers], kind, abilityIds: [...abilityIds],
    references,
  };
}

const ALL = [PLAYER.participantId, DM.participantId, AGENT.participantId];

// Keep each bN at Chebyshev distance N from t-ada's (5,5), and b6 on another scene.
const AROUND: [string, number, number, string][] = [
  ["b1", 6, 6, "s1"], ["b2", 7, 3, "s1"], ["b3", 2, 8, "s1"], ["b4", 9, 1, "s1"], ["b5", 10, 5, "s1"],
  ["b6", 5, 6, "s2"],
];

function world(ada: Actor, opts: { adaToken?: boolean } = {}): State {
  const st = newState();
  st.Scenes["s1"] = { ID: "s1", Name: "Hall", GridWidth: 12, GridHeight: 12 };
  st.Scenes["s2"] = { ID: "s2", Name: "Yard", GridWidth: 12, GridHeight: 12 };
  st.Actors[ada.actorId] = ada;
  if (opts.adaToken !== false) st.Tokens["t-ada"] = { ID: "t-ada", SceneID: "s1", ActorID: ada.actorId, X: 5, Y: 5 };
  for (const [b, x, y, scene] of AROUND) {
    st.Actors[`act-${b}`] = actor(`act-${b}`, `Bee ${b}`, [], {}, [], ActorKind.NON_PARTY);
    st.Tokens[`t-${b}`] = { ID: `t-${b}`, SceneID: scene, ActorID: `act-${b}`, X: x, Y: y };
  }
  return st;
}

const adaHolding = (held: string[], abilityIds: string[]) => actor("act-ada", "Ada", ALL, sheetRefs(...held),
  abilityIds);

interface Setup {
  st: State;
  me: Me;
  list?: Ability[];
  layout?: PanelLayout | null;
  props?: Property[];
  ui?: Partial<PlayerUIState>;
}

interface Opened {
  ui: PlayerUIState;
  sent: ClientCommand[];
  node: () => HTMLElement;
  repaint: () => void;
}

function open(s: Setup): Opened {
  const ui: PlayerUIState = { selectedActorId: "act-ada", selectedAbilityId: "", doorsArmed: false, ...s.ui };
  const sent: ClientCommand[] = [];
  let node: HTMLElement | undefined;
  const layout = s.layout === null ? undefined : (s.layout ?? WINDOW);
  const paint = () => {
    const next = renderPlayerPanel(s.st, s.me, s.list ?? LIST, ui, async (c) => {
      sent.push(c);
      return create(CommandResultSchema, { ok: true });
    }, paint, s.me.role === "player" ? SWITCH : undefined, undefined, s.props, layout);
    if (node === undefined) document.body.appendChild(next);
    else node.replaceWith(next);
    node = next;
  };
  paint();
  return {
    ui, sent, repaint: paint,
    node: () => {
      if (node === undefined) throw new Error("no panel drawn");
      return node;
    },
  };
}

const settle = () => new Promise((r) => setTimeout(r, 0));

function sheetButtons(node: HTMLElement): HTMLButtonElement[] {
  return Array.from(node.querySelectorAll<HTMLButtonElement>(".sheet button"));
}

const offered = (node: HTMLElement) => sheetButtons(node).map((b) => b.textContent ?? "");

function outside(node: HTMLElement): HTMLButtonElement[] {
  return Array.from(node.querySelectorAll<HTMLButtonElement>("button")).filter((b) => b.closest(".sheet") === null);
}

function pressOffer(p: Opened, i: number): void {
  const b = sheetButtons(p.node())[i];
  if (b === undefined) throw new Error(`no offer ${i}`);
  b.click();
}

interface Section {
  name: string;
  items: string[];
}

function sections(node: HTMLElement): Section[] {
  const out: Section[] = [];
  const sheet = node.querySelector(".sheet");
  if (sheet === null) return out;
  for (const el of Array.from(sheet.children)) {
    if (el.tagName === "H3") {
      out.push({ name: el.textContent ?? "", items: [] });
      continue;
    }
    const cur = out[out.length - 1];
    if (cur === undefined) continue;
    for (const item of Array.from(el.querySelectorAll("button, .value, .condition, .reference"))) {
      cur.items.push(item.textContent ?? "");
    }
  }
  return out;
}

interface Shot {
  ua: UseAbility;
  p: Opened;
}

// Do not find a target by its label: a chip carries an actor's name too.
// A target is a button outside the sheet whose click, in a fresh panel,
// sends a use_ability.
async function shots(make: () => Opened): Promise<Shot[]> {
  const n = outside(make().node()).length;
  document.body.innerHTML = "";
  const out: Shot[] = [];
  for (let i = 0; i < n; i++) {
    const p = make();
    const b = outside(p.node())[i];
    if (b === undefined) throw new Error(`button ${i} vanished`);
    b.click();
    await settle();
    const uses = p.sent.filter((c) => c.command.case === "useAbility");
    if (uses.length > 0) {
      expect(p.sent.length).toBe(1);
      const c = uses[0];
      if (c === undefined || c.command.case !== "useAbility") throw new Error("no use_ability");
      out.push({ ua: c.command.value, p });
    }
    document.body.innerHTML = "";
  }
  return out;
}

const targetsOf = (s: Shot[]) => s.map((x) => x.ua.targetIds.join(",")).sort();

function frame(ua: UseAbility) {
  return { actorId: ua.actorId, abilityId: ua.abilityId, referenceId: ua.referenceId, targetIds: ua.targetIds };
}

afterEach(() => {
  document.body.innerHTML = "";
});

const ALL_OFFERS = [`juliet${DASH}The Delta`, `juliet${DASH}The Delta`, "hotel", `The Golf${DASH}foxtrot`,
  `The Golf${DASH}The Echo`];

// VTT-1120
test("qaPBR: each window offers an itemless ability once and an item ability once per fitting reference", () => {
  for (const me of WINDOWS) {
    const p = open({ st: world(adaHolding(["hotel", "juliet", "golf"], [])), me });
    expect([me.role, offered(p.node())]).toEqual([me.role, ALL_OFFERS]);
    document.body.innerHTML = "";
  }
});

// VTT-1120
test("qaPBR: the sheet's ability ids grant nothing and its references grant, in every window", () => {
  for (const me of WINDOWS) {
    const a = open({ st: world(adaHolding(["golf", "hotel"], ["juliet"])), me });
    expect([me.role, offered(a.node())]).toEqual([me.role, ["hotel", `The Golf${DASH}foxtrot`,
      `The Golf${DASH}The Echo`]]);
    document.body.innerHTML = "";
    const b = open({ st: world(adaHolding(["juliet", "golf"], ["hotel"])), me });
    expect([me.role, offered(b.node())]).toEqual([me.role, [`juliet${DASH}The Delta`, `juliet${DASH}The Delta`,
      `The Golf${DASH}foxtrot`, `The Golf${DASH}The Echo`]]);
    document.body.innerHTML = "";
  }
});

// VTT-1120
test("qaPBR: an ability held twice is offered once per item, and one the list lacks not at all", () => {
  const refs = sheetRefs("golf", "hotel", "juliet");
  refs["n-golf-2"] = ref("golf", "november");
  refs["n-hotel-2"] = ref("hotel", "november");
  const st = world(actor("act-ada", "Ada", ALL, refs, []));
  for (const me of WINDOWS) {
    const p = open({ st, me, list: [HOTEL, GOLF] });
    expect([me.role, offered(p.node())]).toEqual([me.role, ["hotel", `The Golf${DASH}foxtrot`,
      `The Golf${DASH}The Echo`]]);
    document.body.innerHTML = "";
  }
});

const SHEET: SheetPage[] = [{
  name: "Front", sections: [
    { name: "Spent from romeo", kind: "abilities", abilities: [{ kind: "resource", resource: "romeo" }] },
    { name: "Costly", kind: "abilities", abilities: [{ kind: "resource", resource: "quebec" }] },
    { name: "Free", kind: "abilities", abilities: [{ kind: "atWill" }] },
  ],
}];

// VTT-1121
test("qaPBR: a declared sheet draws each offer in the section naming its usage, by list then reference id", () => {
  const st = world(adaHolding(["hotel", "juliet", "golf"], []));
  const layout: PanelLayout = { ...WINDOW, sheet: SHEET };
  for (const me of WINDOWS) {
    const p = open({ st, me, layout });
    expect([me.role, sections(p.node())]).toEqual([me.role, [
      { name: "Costly", items: [`juliet${DASH}The Delta`, `juliet${DASH}The Delta`] },
      { name: "Free", items: ["hotel", `The Golf${DASH}foxtrot`, `The Golf${DASH}The Echo`] },
    ]]);
    document.body.innerHTML = "";
    const q = open({ st, me, layout, list: [GOLF, JULIET, HOTEL] });
    expect([me.role, sections(q.node())]).toEqual([me.role, [
      { name: "Costly", items: [`juliet${DASH}The Delta`, `juliet${DASH}The Delta`] },
      { name: "Free", items: [`The Golf${DASH}foxtrot`, `The Golf${DASH}The Echo`, "hotel"] },
    ]]);
    document.body.innerHTML = "";
  }
});

// VTT-1122
test("qaPBR: a button reads the ability's name, else its id, and through a reference an em dash and its entry", () => {
  const st = world(adaHolding(["hotel", "juliet", "golf"], []));
  const named = [{ ...JULIET, name: "The Juliet" }, { ...HOTEL, name: "The Hotel" }, GOLF];
  for (const me of WINDOWS) {
    const p = open({ st, me, list: named });
    expect([me.role, offered(p.node())]).toEqual([me.role, [`The Juliet${DASH}The Delta`,
      `The Juliet${DASH}The Delta`, "The Hotel", `The Golf${DASH}foxtrot`, `The Golf${DASH}The Echo`]]);
    document.body.innerHTML = "";
    const renamed: PanelLayout = { ...WINDOW, catalogue: [{ ...DELTA, name: "" }, { ...FOXTROT, name: "The Fox" },
      ECHO] };
    const q = open({ st, me, layout: renamed });
    expect([me.role, offered(q.node())]).toEqual([me.role, [`juliet${DASH}delta`, `juliet${DASH}delta`, "hotel",
      `The Golf${DASH}The Fox`, `The Golf${DASH}The Echo`]]);
    document.body.innerHTML = "";
  }
});

const THROUGH: [string, string][] = [["juliet", "r-beta"], ["juliet", "r-mid"], ["hotel", ""], ["golf", "r-alpha"],
  ["golf", "r-zed"]];

// VTT-1123
test("qaPBR: a target press sends one use_ability through its button's reference, as the actor, and disarms", async () => {
  const st = world(adaHolding(["hotel", "juliet", "golf"], []));
  for (const me of WINDOWS) {
    for (const [i, [abilityId, referenceId]] of THROUGH.entries()) {
      const s = await shots(() => {
        const p = open({ st, me });
        pressOffer(p, i);
        return p;
      });
      const at = s.find((x) => x.ua.targetIds.join(",") === "act-b1");
      if (at === undefined) throw new Error(`${me.role}: no target act-b1 through offer ${i}`);
      expect([me.role, i, frame(at.ua)]).toEqual([me.role, i,
        { actorId: "act-ada", abilityId, referenceId, targetIds: ["act-b1"] }]);
      expect([me.role, i, at.p.ui.selectedAbilityId]).toEqual([me.role, i, ""]);
      const after = await shots(() => open({ st, me, ui: { ...at.p.ui } }));
      expect([me.role, i, after.length]).toEqual([me.role, i, 0]);
    }
  }
});

// VTT-1123
test("qaPBR: an itemless ability armed after an item one sends no reference", async () => {
  const st = world(adaHolding(["hotel", "juliet", "golf"], []));
  for (const me of WINDOWS) {
    const s = await shots(() => {
      const p = open({ st, me, ui: { selectedReferenceId: "r-zed" } });
      pressOffer(p, 4);
      pressOffer(p, 2);
      return p;
    });
    const at = s.find((x) => x.ua.targetIds.join(",") === "act-b1");
    if (at === undefined) throw new Error(`${me.role}: no target act-b1`);
    expect([me.role, frame(at.ua)]).toEqual([me.role,
      { actorId: "act-ada", abilityId: "hotel", referenceId: "", targetIds: ["act-b1"] }]);
  }
});

// VTT-1123
test("qaPBR: with none selected a DM's and an agent's use goes as the first chip's actor, else as the selected", async () => {
  const st = world(adaHolding(["golf"], []));
  const cy = actor("act-cy", "Cy", ALL, { "n-hotel": ref("hotel", "november") }, ["golf"]);
  const both = newState();
  both.Scenes = st.Scenes;
  both.Actors["act-cy"] = cy;
  for (const [k, v] of Object.entries(st.Actors)) both.Actors[k] = v;
  for (const [k, v] of Object.entries(st.Tokens)) both.Tokens[k] = v;
  both.Tokens["t-cy"] = { ID: "t-cy", SceneID: "s1", ActorID: "act-cy", X: 6, Y: 5 };
  const ids: Record<string, string> = { Ada: "act-ada", Cy: "act-cy" };
  const offersOf: Record<string, string[]> = {
    "act-ada": [`The Golf${DASH}foxtrot`, `The Golf${DASH}The Echo`], "act-cy": ["hotel"],
  };
  for (const me of [DM, AGENT]) {
    const first = open({ st: both, me, ui: { selectedActorId: "" } });
    const chip = Array.from(first.node().querySelectorAll(":scope > .row button"))[0]?.textContent ?? "";
    const firstId = ids[chip];
    if (firstId === undefined) throw new Error(`${me.role}: first chip ${chip} names no actor`);
    const otherId = firstId === "act-ada" ? "act-cy" : "act-ada";
    expect([me.role, offered(first.node())]).toEqual([me.role, offersOf[firstId] ?? []]);
    document.body.innerHTML = "";
    for (const [selected, as] of [["", firstId], [otherId, otherId]] as const) {
      const s = await shots(() => {
        const p = open({ st: both, me, ui: { selectedActorId: selected } });
        pressOffer(p, 0);
        return p;
      });
      const at = s.find((x) => x.ua.targetIds.join(",") === "act-b1");
      if (at === undefined) throw new Error(`${me.role}: no target act-b1 as ${as}`);
      expect([me.role, selected, at.ua.actorId]).toEqual([me.role, selected, as]);
    }
  }
});

const REACH: string[][] = [
  ["act-ada", "act-b1"],
  ["act-ada", "act-b1"],
  ["act-ada", "act-b1", "act-b2", "act-b3"],
  ["act-ada", "act-b1", "act-b2", "act-b3", "act-b4"],
  ["act-ada", "act-b1", "act-b2"],
];

// VTT-1125
test("qaPBR: targets reach as far as the ability's range, or the armed reference's entry's value", async () => {
  const st = world(adaHolding(["hotel", "juliet", "golf"], []));
  for (const me of WINDOWS) {
    for (const [i, want] of REACH.entries()) {
      const s = await shots(() => {
        const p = open({ st, me });
        pressOffer(p, i);
        return p;
      });
      expect([me.role, i, targetsOf(s)]).toEqual([me.role, i, [...want].sort()]);
    }
  }
});

// VTT-1125
test("qaPBR: no target is offered while the acting actor has no token", async () => {
  const st = world(adaHolding(["hotel", "juliet", "golf"], []), { adaToken: false });
  for (const me of WINDOWS) {
    for (const i of [2, 4]) {
      const s = await shots(() => {
        const p = open({ st, me });
        pressOffer(p, i);
        return p;
      });
      expect([me.role, i, s.length]).toEqual([me.role, i, 0]);
    }
  }
});

const EMPTY = { x: 1, y: 1 };

function boardClick(me: Me, st: State, ui: PlayerUIState): ClientCommand | null {
  return me.role === "player"
    ? playerClickFor(st, me, ui, ["act-ada"], EMPTY, LIST, WINDOW)
    : moveCommandFor(st, me, ui, EMPTY, LIST, WINDOW);
}

function moved(c: ClientCommand | null) {
  if (c === null || c.command.case !== "moveToken") return c === null ? null : c.command.case;
  return { tokenId: c.command.value.tokenId, x: c.command.value.to?.x, y: c.command.value.to?.y };
}

// D15 VTT-1162
test("qaPBR: a board click with an ability armed sends nothing, and moves once a target press disarms it", async () => {
  const st = world(adaHolding(["hotel", "juliet", "golf"], []));
  for (const me of WINDOWS) {
    for (const i of [2, 4]) {
      const p = open({ st, me });
      pressOffer(p, i);
      expect([me.role, i, p.ui.selectedAbilityId === ""]).toEqual([me.role, i, false]);
      expect([me.role, i, moved(boardClick(me, st, p.ui))]).toEqual([me.role, i, null]);
      const s = await shots(() => {
        const q = open({ st, me, ui: { ...p.ui } });
        return q;
      });
      const at = s.find((x) => x.ua.targetIds.join(",") === "act-b1");
      if (at === undefined) throw new Error(`${me.role}: no target act-b1`);
      expect([me.role, i, moved(boardClick(me, st, at.p.ui))]).toEqual([me.role, i,
        { tokenId: "t-ada", x: 1, y: 1 }]);
      document.body.innerHTML = "";
    }
  }
});

// VTT-1162
test("qaPBR: an ability the sheet names only in its ability ids arms nothing: no target, and a click moves", async () => {
  const st = world(adaHolding(["golf", "hotel"], ["juliet"]));
  for (const me of WINDOWS) {
    const ui = { selectedAbilityId: "juliet", selectedReferenceId: "r-mid" };
    const s = await shots(() => open({ st, me, ui }));
    expect([me.role, s.length]).toEqual([me.role, 0]);
    const p = open({ st, me, ui });
    expect([me.role, moved(boardClick(me, st, p.ui))]).toEqual([me.role, { tokenId: "t-ada", x: 1, y: 1 }]);
    document.body.innerHTML = "";
  }
});

// SPEC-022, "What the browser client holds, and what it offers".
test("qaPBR: an item ability armed through a reference that does not fit it offers no target", async () => {
  const st = world(adaHolding(["hotel", "juliet", "golf"], []));
  for (const me of WINDOWS) {
    for (const r of ["r-mid", "r-kilo", "r-odd"]) {
      const s = await shots(() => open({ st, me, ui: { selectedAbilityId: "golf", selectedReferenceId: r } }));
      expect([me.role, r, s.length]).toEqual([me.role, r, 0]);
    }
  }
});

const CONDS: ConditionDef[] = [{ id: "quebec", name: "Quebec Mark", description: "" }];

// VTT-1124
test("qaPBR: with no sheet the page is Values, Conditions, Abilities, then each place not known to hold abilities", () => {
  const ada = adaHolding(["hotel", "juliet", "golf"], []);
  const st = world(ada);
  st.Conditions["act-ada"] = [{ ID: "quebec", Source: "dm", AppliedSeq: 1 }];
  for (const me of WINDOWS) {
    for (const sheet of [undefined, []]) {
      const p = open({ st, me, props: PROPS, layout: { ...WINDOW, conditions: CONDS, sheet } });
      expect([me.role, p.node().querySelectorAll(".tab").length]).toEqual([me.role, 0]);
      expect([me.role, sections(p.node()).map((x) => x.name)]).toEqual([me.role,
        ["Values", "Conditions", "Abilities", "The Mike", "kilo"]]);
      const [values, , abilities] = sections(p.node());
      expect([me.role, values?.items]).toEqual([me.role, ["Romeo Grip 7", "Quebec Pool 3/5"]]);
      expect([me.role, abilities?.items]).toEqual([me.role, ALL_OFFERS]);
      document.body.innerHTML = "";
    }
    const bare = world(ada);
    const q = open({ st: bare, me, props: PROPS, layout: { ...WINDOW, places: [NOVEMBER, MIKE] } });
    expect([me.role, sections(q.node()).map((x) => x.name)]).toEqual([me.role,
      ["Values", "Abilities", "The Mike", "kilo"]]);
    document.body.innerHTML = "";
  }
});

// VTT-1124
test("qaPBR: with no ruleset the page draws each place holding a reference by key, abilities' place included", () => {
  const refs: Record<string, Reference> = {};
  refs["n-golf"] = ref("golf", "november");
  refs["r-zed"] = ref("echo", "mike");
  refs["r-kilo"] = ref("delta", "kilo");
  refs["r-alpha"] = ref("foxtrot", "mike");
  const ada = actor("act-ada", "Ada", ALL, refs, ["hotel"]);
  ada.attributes = { romeo: 7, quebec: 2 };
  const st = world(ada);
  st.Conditions["act-ada"] = [{ ID: "quebec", Source: "dm", AppliedSeq: 1 }];
  for (const me of WINDOWS) {
    for (const layout of [null, {}]) {
      const p = open({ st, me, list: [], layout });
      expect([me.role, p.node().querySelectorAll(".tab").length]).toEqual([me.role, 0]);
      expect([me.role, sections(p.node()).map((x) => x.name)]).toEqual([me.role,
        ["Values", "Conditions", "kilo", "mike", "november"]]);
      expect([me.role, sections(p.node())[0]?.items]).toEqual([me.role, ["quebec 2", "quebec 3/5", "romeo 7"]]);
      expect([me.role, sheetButtons(p.node()).length]).toEqual([me.role, 0]);
      document.body.innerHTML = "";
    }
  }
});
