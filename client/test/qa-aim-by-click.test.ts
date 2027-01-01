import "./support/dom";
import { describe, expect, test } from "bun:test";
import { toJson } from "@bufbuild/protobuf";
import {
  ClientCommandSchema,
  type ClientCommand,
  type CommandResult,
} from "../../contract/gen/ts/vtt/v1/commands_pb";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";
import { moveToken, openDoor, setViewpoint, useAbility } from "../src/commands";
import type { Ability, Me } from "../src/metadata";
import { newState, type State } from "../src/state";
import { doorCommandFor } from "../src/view/doors";
import { namer } from "../src/view/naming";
import {
  aimedAt,
  moveCommandFor,
  playerClickFor,
  renderPlayerPanel,
  sendAimed,
  type PanelLayout,
  type PlayerUIState,
  type Switcher,
} from "../src/view/player";

type Role = "player" | "dm" | "agent";
type Cell = { x: number; y: number };

const EVERYONE: Ability["aimAt"] = ["own_team", "allied", "neutral", "enemy"];
const ZAP: Ability = { id: "zap", name: "Zap", range: 3, maxTargets: 1, usage: { kind: "atWill" }, aimAt: EVERYONE };
const SLASH: Ability = {
  id: "slash",
  name: "Slash",
  rangeFrom: "reach",
  maxTargets: 1,
  usage: { kind: "atWill" },
  item: { place: "hand", form: "weapon" },
  aimAt: EVERYONE,
};
const BRACE: Ability = { id: "brace", name: "Brace", range: 0, maxTargets: 1, usage: { kind: "atWill" }, aimAt: EVERYONE };
const BOLT: Ability = { id: "bolt", name: "", range: 3, maxTargets: 1, usage: { kind: "atWill" }, aimAt: EVERYONE };
const ABILITIES: Ability[] = [ZAP, SLASH, BRACE, BOLT];

const LAYOUT: PanelLayout = {
  catalogue: [
    { id: "sword", name: "Sword", description: "", categories: {}, perValue: {}, form: "weapon", values: { reach: 1 } },
    { id: "glaive", name: "Glaive", description: "", categories: {}, perValue: {}, form: "weapon", values: { reach: 2 } },
  ],
  places: [
    { key: "hand", name: "Hand", description: "", forms: ["weapon"], abilities: false, copies: false, states: [] },
    { key: "powers", name: "Powers", description: "", forms: [], abilities: true, copies: false, states: [] },
  ],
};

const HERO: Cell = { x: 4, y: 4 };
const ALLY: Cell = { x: 5, y: 5 };
const TWIN: Cell = { x: 3, y: 5 };
const FAR_ALLY: Cell = { x: 10, y: 4 };
const GOB_A: Cell = { x: 4, y: 6 };
const GOB_B: Cell = { x: 2, y: 3 };
const GOB_FAR: Cell = { x: 9, y: 9 };
const GOB_DARK: Cell = { x: 4, y: 2 };
const STACK: Cell = { x: 6, y: 3 };
const OTHER_SCENE: Cell = { x: 3, y: 3 };
const EMPTY: Cell = { x: 6, y: 6 };

interface Options {
  role: Role;
  /** The actor the window acts as; "" leaves the panel to pick. */
  actAs?: string;
  twinIsMine?: boolean;
  noVisible?: boolean;
  door?: Cell;
  watchable?: string[];
  answer?: boolean;
}

interface Win {
  st: State;
  me: Me;
  ui: PlayerUIState;
  watchable: string[];
  sent: ClientCommand[];
  asked: string[];
  order: string[];
  answer: boolean;
}

function world(o: Options): State {
  const st = newState();
  st.Scenes["s1"] = { ID: "s1", Name: "Cellar", GridWidth: 12, GridHeight: 12 };
  st.Scenes["s2"] = { ID: "s2", Name: "Hall", GridWidth: 12, GridHeight: 12 };
  if (o.door) {
    st.Scenes["s2"].Tiles = { [`${o.door.x},${o.door.y}`]: { Kind: "door", Material: "", Art: "" } };
    st.Scenes["s2"].OpenDoors = {};
  }
  const actor = (id: string, name: string, kind: ActorKind, controllers: string[]): void => {
    st.Actors[id] = {
      actorId: id,
      name,
      moduleId: "",
      attributes: {},
      resources: {},
      categories: {}, perValue: {}, controllerId: controllers[0] ?? "",
      controllerIds: controllers,
      teamId: kind === ActorKind.PARTY_MEMBER ? "crew" : "", kind,
      references: {
        r1: { entryId: "sword", place: "hand", state: "" },
        r2: { entryId: "glaive", place: "hand", state: "" },
        a1: { entryId: "zap", place: "powers", state: "" },
        a2: { entryId: "slash", place: "powers", state: "" },
        a3: { entryId: "brace", place: "powers", state: "" },
        a4: { entryId: "bolt", place: "powers", state: "" },
      },
    };
  };
  const token = (id: string, scene: string, actorId: string, at: Cell): void => {
    st.Tokens[id] = { ID: id, SceneID: scene, ActorID: actorId, X: at.x, Y: at.y };
  };
  const boss = o.role === "player" ? [] : ["boss"];
  actor("hero", "Hero", ActorKind.PARTY_MEMBER, ["p1", ...boss]);
  actor("twin", "Twin", ActorKind.PARTY_MEMBER, [o.twinIsMine ? "p1" : "p3"]);
  actor("ally", "Ally", ActorKind.PARTY_MEMBER, ["p2"]);
  actor("far", "Faraway", ActorKind.PARTY_MEMBER, ["p2"]);
  for (const id of ["gobA", "gobB", "gobFar", "gobDark", "stack1", "stack2", "gobOther"]) {
    actor(id, `Goblin ${id}`, ActorKind.NON_PARTY, id === o.actAs ? boss : []);
  }
  token("t-hero", "s2", "hero", HERO);
  token("t-twin", "s2", "twin", TWIN);
  token("t-ally", "s2", "ally", ALLY);
  token("t-far", "s2", "far", FAR_ALLY);
  token("t-gobA", "s2", "gobA", GOB_A);
  token("t-gobB", "s2", "gobB", GOB_B);
  token("t-gobFar", "s2", "gobFar", GOB_FAR);
  token("t-gobDark", "s2", "gobDark", GOB_DARK);
  token("t-stack1", "s2", "stack1", STACK);
  token("t-stack2", "s2", "stack2", STACK);
  token("t-other", "s1", "gobOther", OTHER_SCENE);
  if (o.role === "player" && !o.noVisible) {
    const visible: Record<string, boolean> = {};
    for (let x = 0; x < 12; x++) {
      for (let y = 0; y < 12; y++) {
        if (!(x === GOB_DARK.x && y === GOB_DARK.y)) visible[`${x},${y}`] = true;
      }
    }
    st.Scenes["s2"].Visible = visible;
  }
  return st;
}

function open(o: Options): Win {
  const me: Me =
    o.role === "player"
      ? { participantId: "p1", name: "Pat", role: "player" }
      : { participantId: "boss", name: "Boss", role: o.role };
  return {
    st: world(o),
    me,
    ui: { selectedActorId: o.actAs ?? "hero", selectedAbilityId: "", doorsArmed: false },
    watchable: o.watchable ?? ["ally", "far", "hero", "twin"],
    sent: [],
    asked: [],
    order: [],
    answer: o.answer ?? true,
  };
}

function send(w: Win): (c: ClientCommand) => Promise<CommandResult> {
  return (c) => {
    w.sent.push(c);
    w.order.push("send");
    return Promise.resolve({ ok: true, requestId: c.requestId } as CommandResult);
  };
}

function confirm(w: Win): (q: string) => boolean {
  return (q) => {
    w.asked.push(q);
    w.order.push("ask");
    return w.answer;
  };
}

function panel(w: Win): HTMLElement {
  const switcher: Switcher | undefined =
    w.me.role === "player"
      ? { actors: w.watchable.map((id) => ({ actorId: id, name: w.st.Actors[id]?.name ?? "" })), onSwitch: () => {} }
      : undefined;
  return renderPlayerPanel(
    w.st, w.me, ABILITIES, w.ui, send(w), () => {}, switcher, undefined, undefined, LAYOUT, undefined, confirm(w),
  );
}

function targetButtons(w: Win): HTMLElement[] {
  return Array.from(panel(w).querySelectorAll<HTMLElement>('button[data-action="use-ability"]'));
}

function arm(w: Win, label: string): void {
  const button = Array.from(panel(w).querySelectorAll<HTMLElement>("button")).find((b) => b.textContent === label);
  if (!button) throw new Error(`the panel offers no button reading ${label}`);
  button.click();
}

/** The tokens SPEC-022 says get a button: the acting token's scene, within reach, by token id. */
function buttoned(w: Win, actingToken: string, reach: number): string[] {
  const from = w.st.Tokens[actingToken];
  if (!from) return [];
  return Object.values(w.st.Tokens)
    .filter((t) => t.SceneID === from.SceneID && Math.max(Math.abs(t.X - from.X), Math.abs(t.Y - from.Y)) <= reach)
    .map((t) => t.ID)
    .sort();
}

function press(w: Win, actingToken: string, reach: number, tokenId: string): void {
  const ids = buttoned(w, actingToken, reach);
  const buttons = targetButtons(w);
  expect(buttons.length).toBe(ids.length);
  const button = buttons[ids.indexOf(tokenId)];
  if (!button) throw new Error(`no target button for ${tokenId}`);
  button.click();
}

/** A board click as the three exported click functions and the aim answer it. */
function click(w: Win, cell: Cell): void {
  if (w.me.role !== "player" && w.ui.doorsArmed) {
    const door = doorCommandFor(w.st, true, cell);
    if (door) void send(w)(door);
    return;
  }
  const aimed = aimedAt(
    w.st, w.me, w.ui, w.me.role === "player" ? w.watchable : undefined, cell, ABILITIES, LAYOUT,
  );
  if (aimed) {
    sendAimed(w.st, w.me, w.ui, aimed, confirm(w), send(w), () => {});
    return;
  }
  const cmd =
    w.me.role === "player"
      ? playerClickFor(w.st, w.me, w.ui, w.watchable, cell, ABILITIES, LAYOUT)
      : moveCommandFor(w.st, w.me, w.ui, cell, ABILITIES, LAYOUT);
  if (cmd) void send(w)(cmd);
}

const settle = (): Promise<void> => new Promise((r) => setTimeout(r, 0));

function body(c: ClientCommand | undefined): unknown {
  if (!c) return undefined;
  const json = toJson(ClientCommandSchema, c) as Record<string, unknown>;
  delete json["requestId"];
  return json;
}

const ROLES: Role[] = ["player", "dm", "agent"];

interface Pair {
  label: string;
  ability: string;
  reference: string;
  reach: number;
}
const ZAP_PAIR: Pair = { label: "Zap", ability: "zap", reference: "", reach: 3 };
const GLAIVE_PAIR: Pair = { label: "Slash — Glaive", ability: "slash", reference: "r2", reach: 2 };
const SWORD_PAIR: Pair = { label: "Slash — Sword", ability: "slash", reference: "r1", reach: 1 };

const TARGETS = [
  { what: "a stranger", token: "t-gobA", actor: "gobA", cell: GOB_A },
  { what: "a watchable ally in reach", token: "t-ally", actor: "ally", cell: ALLY },
  { what: "the acting actor's own square", token: "t-hero", actor: "hero", cell: HERO },
];

describe("VTT-1221: an armed click on a square with one buttoned token does what its button does", () => {
  for (const role of ROLES) {
    for (const pair of [ZAP_PAIR, GLAIVE_PAIR]) {
      for (const target of TARGETS) {
        test(`VTT-1221 VTT-1312: ${role}, ${pair.label}, on ${target.what}`, async () => {
          const pressed = open({ role });
          arm(pressed, pair.label);
          press(pressed, "t-hero", pair.reach, target.token);
          await settle();

          const clicked = open({ role });
          arm(clicked, pair.label);
          click(clicked, target.cell);
          await settle();

          expect(pressed.sent.length).toBe(1);
          expect(clicked.sent.length).toBe(1);
          expect(body(clicked.sent[0])).toEqual(body(pressed.sent[0]));
          expect(body(clicked.sent[0])).toEqual(
            body(useAbility("hero", pair.ability, [target.actor], pair.reference)),
          );
          expect(clicked.sent.map((c) => c.command.case)).toEqual(["useAbility"]);

          expect(targetButtons(clicked).length).toBe(0);
          expect(targetButtons(pressed).length).toBe(0);
          expect(clicked.ui.selectedAbilityId).toBe("");

          // VTT-1162
          click(clicked, EMPTY);
          expect(body(clicked.sent[1])).toEqual(body(moveToken("t-hero", EMPTY)));
        });
      }
    }
  }

  test("VTT-1221: a player who holds no Visible for the scene aims by a click", async () => {
    const w = open({ role: "player", noVisible: true });
    arm(w, "Zap");
    click(w, GOB_DARK);
    await settle();
    expect(w.sent.map(body)).toEqual([body(useAbility("hero", "zap", ["gobDark"], ""))]);
  });

  test("VTT-1221 VTT-1312: a click aims as the first chip's actor when none is selected", async () => {
    const pressed = open({ role: "player", actAs: "", watchable: ["hero", "ally"] });
    arm(pressed, "Zap");
    press(pressed, "t-hero", 3, "t-gobB");
    const w = open({ role: "player", actAs: "", watchable: ["hero", "ally"] });
    arm(w, "Zap");
    click(w, GOB_B);
    await settle();
    expect(w.sent.map(body)).toEqual([body(useAbility("hero", "zap", ["gobB"], ""))]);
    expect(w.sent.map(body)).toEqual(pressed.sent.map(body));
  });

  test("VTT-1221 VTT-1313: the armed reference's reach decides, a glaive reaching where a sword does not", async () => {
    const glaive = open({ role: "player" });
    arm(glaive, GLAIVE_PAIR.label);
    click(glaive, GOB_A);
    await settle();
    expect(glaive.sent.map(body)).toEqual([body(useAbility("hero", "slash", ["gobA"], "r2"))]);

    const sword = open({ role: "player" });
    arm(sword, SWORD_PAIR.label);
    click(sword, GOB_A);
    await settle();
    expect(sword.sent).toEqual([]);
    expect(sword.ui.selectedAbilityId).toBe("slash");
    expect(sword.ui.selectedReferenceId).toBe("r1");
  });
});

describe("VTT-1222: an armed click anywhere else sends nothing and leaves the pair armed", () => {
  const CASES = [
    { what: "an empty square", cell: EMPTY },
    { what: "a square with two buttoned tokens", cell: STACK },
    { what: "a token out of reach", cell: GOB_FAR },
    { what: "a watchable ally out of reach", cell: FAR_ALLY },
    { what: "the square a token of another scene stands on", cell: OTHER_SCENE },
  ];
  for (const role of ROLES) {
    for (const c of CASES) {
      test(`VTT-1222: ${role}, ${c.what}`, async () => {
        const w = open({ role });
        arm(w, "Zap");
        const before = targetButtons(w).length;
        expect(before).toBe(buttoned(w, "t-hero", 3).length);
        expect(buttoned(w, "t-hero", 3)).toContain("t-stack1");
        expect(buttoned(w, "t-hero", 3)).toContain("t-stack2");

        click(w, c.cell);
        await settle();

        expect(w.sent).toEqual([]);
        expect(w.asked).toEqual([]);
        expect(w.ui.selectedAbilityId).toBe("zap");
        expect(targetButtons(w).length).toBe(before);
      });
    }
  }

  test("VTT-1222 VTT-935: a player, an unseen square where a buttoned token is remembered", async () => {
    const w = open({ role: "player" });
    arm(w, "Zap");
    expect(buttoned(w, "t-hero", 3)).toContain("t-gobDark");
    const before = targetButtons(w).length;
    expect(before).toBe(buttoned(w, "t-hero", 3).length);

    click(w, GOB_DARK);
    await settle();

    expect(w.sent).toEqual([]);
    expect(w.ui.selectedAbilityId).toBe("zap");
    expect(targetButtons(w).length).toBe(before);
  });
});

describe("VTT-888: the door tool armed in a DM's or an agent's window", () => {
  for (const role of ["dm", "agent"] as Role[]) {
    test(`VTT-888 VTT-1221: ${role}, a click on a door square holding a buttoned token works the door`, async () => {
      const w = open({ role, door: ALLY });
      arm(w, "Zap");
      w.ui.doorsArmed = true;

      expect(aimedAt(w.st, w.me, w.ui, undefined, ALLY, ABILITIES, LAYOUT)).toBeNull();
      click(w, ALLY);
      await settle();

      expect(w.sent.map(body)).toEqual([body(openDoor("s2", ALLY))]);
      expect(w.ui.selectedAbilityId).toBe("zap");
    });

    test(`VTT-888 VTT-1221: ${role}, a click on a buttoned token off a door sends nothing`, async () => {
      const w = open({ role, door: ALLY });
      arm(w, "Zap");
      w.ui.doorsArmed = true;

      expect(aimedAt(w.st, w.me, w.ui, undefined, GOB_A, ABILITIES, LAYOUT)).toBeNull();
      click(w, GOB_A);
      await settle();

      expect(w.sent).toEqual([]);
      expect(w.ui.selectedAbilityId).toBe("zap");
    });
  }
});

describe("nothing armed", () => {
  test("VTT-1472: a player's click on a watchable ally's square switches viewpoint", () => {
    const w = open({ role: "player" });
    click(w, ALLY);
    expect(w.sent.map(body)).toEqual([body(setViewpoint("ally"))]);
    expect(w.asked).toEqual([]);
  });

  test("VTT-1472: a player's click on an ally out of an ability's reach switches viewpoint", () => {
    const w = open({ role: "player" });
    click(w, FAR_ALLY);
    expect(w.sent.map(body)).toEqual([body(setViewpoint("far"))]);
  });

  for (const role of ROLES) {
    test(`VTT-939 VTT-1162: ${role}, a click on an open square moves`, () => {
      const w = open({ role });
      click(w, EMPTY);
      expect(w.sent.map(body)).toEqual([body(moveToken("t-hero", EMPTY))]);
    });
  }

  test("VTT-1472: an ability armed and pressed off again leaves the ally's square a switch", () => {
    const w = open({ role: "player" });
    arm(w, "Zap");
    arm(w, "Zap");
    click(w, ALLY);
    expect(w.sent.map(body)).toEqual([body(setViewpoint("ally"))]);
  });
});

describe("VTT-1310: a player is asked before aiming at another actor of the own team", () => {
  const WAYS = [
    { way: "button", aim: (w: Win): void => press(w, "t-hero", 3, "t-ally") },
    { way: "click", aim: (w: Win): void => click(w, ALLY) },
  ];
  for (const { way, aim } of WAYS) {
    test(`VTT-1310: by ${way}, yes asks once, then sends and disarms`, async () => {
      const w = open({ role: "player", answer: true });
      arm(w, "Zap");
      aim(w);
      await settle();

      expect(w.order).toEqual(["ask", "send"]);
      expect(w.asked).toEqual([`Use Zap on ${namer(w.st, [], false, ABILITIES).token("t-ally")}?`]);
      expect(w.asked[0]).toContain("Ally");
      expect(w.sent.map(body)).toEqual([body(useAbility("hero", "zap", ["ally"], ""))]);
      expect(w.ui.selectedAbilityId).toBe("");
      expect(targetButtons(w).length).toBe(0);
    });

    test(`VTT-1310: by ${way}, no sends nothing and stays armed, and a second attempt asks again`, async () => {
      const w = open({ role: "player", answer: false });
      arm(w, "Zap");
      aim(w);
      await settle();

      expect(w.asked.length).toBe(1);
      expect(w.sent).toEqual([]);
      expect(w.ui.selectedAbilityId).toBe("zap");
      expect(targetButtons(w).length).toBe(buttoned(w, "t-hero", 3).length);

      aim(w);
      await settle();
      expect(w.asked.length).toBe(2);
      expect(w.sent).toEqual([]);

      w.answer = true;
      aim(w);
      await settle();
      expect(w.order).toEqual(["ask", "ask", "ask", "send"]);
      expect(w.sent.map(body)).toEqual([body(useAbility("hero", "zap", ["ally"], ""))]);
    });

    test(`VTT-1310: by ${way}, the question names an item's ability without the item`, async () => {
      const w = open({ role: "player" });
      arm(w, GLAIVE_PAIR.label);
      if (way === "button") press(w, "t-hero", 2, "t-ally");
      else click(w, ALLY);
      await settle();
      expect(w.asked).toEqual(["Use Slash on Ally?"]);
      expect(w.sent.map(body)).toEqual([body(useAbility("hero", "slash", ["ally"], "r2"))]);
    });

    test(`VTT-1310: by ${way}, the question names an ability with no display name by its id`, async () => {
      const w = open({ role: "player" });
      w.ui.selectedAbilityId = "bolt";
      w.ui.selectedReferenceId = "";
      aim(w);
      await settle();
      expect(w.asked).toEqual(["Use bolt on Ally?"]);
    });

    test(`VTT-1310: by ${way}, the question names the target as the window names its token`, async () => {
      const w = open({ role: "player" });
      const ally = w.st.Tokens["t-ally"];
      if (!ally) throw new Error("fixture");
      ally.Name = "Brother Tuck";
      const name = namer(w.st, [], false, ABILITIES).token("t-ally");
      arm(w, "Zap");
      aim(w);
      await settle();
      expect(w.asked).toEqual([`Use Zap on ${name}?`]);
    });

    test(`VTT-1310: by ${way}, a player acting as one of their two party members is asked about the other`, async () => {
      const w = open({ role: "player", twinIsMine: true, answer: false });
      arm(w, "Zap");
      if (way === "button") press(w, "t-hero", 3, "t-twin");
      else click(w, TWIN);
      await settle();
      expect(w.asked).toEqual(["Use Zap on Twin?"]);
      expect(w.sent).toEqual([]);

      w.answer = true;
      if (way === "button") press(w, "t-hero", 3, "t-twin");
      else click(w, TWIN);
      await settle();
      expect(w.order).toEqual(["ask", "ask", "send"]);
      expect(w.sent.map(body)).toEqual([body(useAbility("hero", "zap", ["twin"], ""))]);
    });
  }
});

describe("VTT-1311: every other use is sent with no question", () => {
  const SILENT: { title: string; o: Options; token: string; cell: Cell; actor: string; as: string }[] = [
    { title: "a player at the acting actor", o: { role: "player" }, token: "t-hero", cell: HERO, actor: "hero", as: "hero" },
    { title: "a player at a non-party actor", o: { role: "player" }, token: "t-gobB", cell: GOB_B, actor: "gobB", as: "hero" },
    { title: "a DM as a party member at another party member", o: { role: "dm" }, token: "t-ally", cell: ALLY, actor: "ally", as: "hero" },
    { title: "an agent as a party member at another party member", o: { role: "agent" }, token: "t-ally", cell: ALLY, actor: "ally", as: "hero" },
    { title: "a DM at a non-party actor", o: { role: "dm" }, token: "t-gobA", cell: GOB_A, actor: "gobA", as: "hero" },
    { title: "a DM as a non-party actor at a party member", o: { role: "dm", actAs: "gobA" }, token: "t-hero", cell: HERO, actor: "hero", as: "gobA" },
  ];
  for (const s of SILENT) {
    for (const way of ["button", "click"]) {
      test(`VTT-1311: ${s.title}, by ${way}`, async () => {
        const w = open({ ...s.o, answer: false });
        arm(w, "Zap");
        if (way === "button") press(w, `t-${s.as}`, 3, s.token);
        else click(w, s.cell);
        await settle();
        expect(w.asked).toEqual([]);
        expect(w.sent.map(body)).toEqual([body(useAbility(s.as, "zap", [s.actor], ""))]);
        expect(w.ui.selectedAbilityId).toBe("");
      });
    }
  }
});

describe("VTT-1313: an ability whose reach is zero", () => {
  for (const role of ROLES) {
    test(`VTT-1313 VTT-1221: ${role}, it aims at the acting actor's own square`, async () => {
      const w = open({ role });
      arm(w, "Brace");
      expect(targetButtons(w).length).toBe(1);
      click(w, HERO);
      await settle();
      expect(w.sent.map(body)).toEqual([body(useAbility("hero", "brace", ["hero"], ""))]);
      expect(w.asked).toEqual([]);
      expect(w.ui.selectedAbilityId).toBe("");
    });

    test(`VTT-1313 VTT-1222: ${role}, a click on the next square's token sends nothing`, async () => {
      const w = open({ role });
      arm(w, "Brace");
      click(w, ALLY);
      click(w, TWIN);
      click(w, EMPTY);
      await settle();
      expect(w.sent).toEqual([]);
      expect(w.asked).toEqual([]);
      expect(w.ui.selectedAbilityId).toBe("brace");
      expect(targetButtons(w).length).toBe(1);
    });
  }
});
