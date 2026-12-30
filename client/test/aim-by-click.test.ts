import "./support/dom";
import { test, expect, afterEach } from "bun:test";
import { toJson } from "@bufbuild/protobuf";
import {
  aimedAt, markAim, moveCommandFor, playerClickFor, renderPlayerPanel, sendAimed, type PlayerUIState,
} from "../src/view/player";
import { armedAim } from "../src/player";
import { newState, type Actor, type Reference, type State } from "../src/state";
import type { Ability, CatalogueEntry, Me, PlaceDef } from "../src/metadata";
import { ClientCommandSchema, type ClientCommand } from "../../contract/gen/ts/vtt/v1/commands_pb";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";
import { UNNAMED } from "../src/view/naming";
import { ok } from "./support/answers";

const EVERYONE: Ability["aimAt"] = ["own_team", "allied", "neutral", "enemy"];
const HOTEL: Ability = {
  id: "hotel", name: "Hotel", range: 1, maxTargets: 1, usage: { kind: "atWill" }, aimAt: EVERYONE,
};
const GOLF: Ability = {
  id: "golf", name: "Golf", range: 1, maxTargets: 1, usage: { kind: "atWill" }, item: { place: "mike", form: "zulu" },
  aimAt: EVERYONE,
};
const JULIET: Ability = {
  id: "juliet", name: "Juliet", rangeFrom: "romeo", maxTargets: 1, usage: { kind: "atWill" },
  item: { place: "mike", form: "zulu" }, aimAt: EVERYONE,
};
const NAMELESS: Ability = {
  id: "lima", name: "", range: 1, maxTargets: 1, usage: { kind: "atWill" }, aimAt: EVERYONE,
};
const LIST = [HOTEL, GOLF, JULIET, NAMELESS];

const CATALOGUE: CatalogueEntry[] = [
  { id: "foxtrot", name: "Foxtrot", description: "", categories: {}, perValue: {}, form: "zulu", values: { quebec: 2 } },
];
const PLACES: PlaceDef[] = [
  { key: "mike", name: "Mike", description: "", forms: ["zulu"], abilities: false, copies: true, states: [] },
  { key: "november", name: "November", description: "", forms: [], abilities: true, copies: false, states: [] },
];
const LAYOUT = { places: PLACES, catalogue: CATALOGUE };

const HELD: Record<string, Reference> = {
  "n-hotel": { entryId: "hotel", place: "november", state: "" },
  "n-golf": { entryId: "golf", place: "november", state: "" },
  "n-juliet": { entryId: "juliet", place: "november", state: "" },
  "n-lima": { entryId: "lima", place: "november", state: "" },
  "w-mid": { entryId: "foxtrot", place: "mike", state: "" },
};

const PLAYER: Me = { participantId: "p-1", name: "Pat", role: "player" };
const DM: Me = { participantId: "p-dm", name: "Dee", role: "dm" };
const AGENT: Me = { participantId: "p-agent", name: "Agent", role: "agent" };
const ROLES = [PLAYER, DM, AGENT];

function actor(id: string, name: string, kind: ActorKind, controller = ""): Actor {
  return {
    actorId: id, name, moduleId: "", attributes: {}, resources: {},
    categories: {}, perValue: {}, controllerId: controller, controllerIds: controller === "" ? [] : [controller], teamId: kind === ActorKind.PARTY_MEMBER ? "crew" : "", kind,
    references: kind === ActorKind.PARTY_MEMBER ? HELD : {},
  };
}

// Ayla acts from (1,1). Two creatures no player's window can name stand within
// her reach of 1, Bram beside her and Cato out of it.
function board(me: Me = PLAYER): State {
  const st = newState();
  st.Scenes["s-1"] = { ID: "s-1", Name: "Hall", GridWidth: 8, GridHeight: 4 };
  for (const a of [
    actor("a-1", "Ayla", ActorKind.PARTY_MEMBER, me.participantId),
    actor("a-2", "Bram", ActorKind.PARTY_MEMBER, me.participantId),
    actor("a-3", "Cato", ActorKind.PARTY_MEMBER, me.participantId),
    actor("m-1", "Goblin", ActorKind.NON_PARTY),
    actor("m-2", "Goblin", ActorKind.NON_PARTY),
    actor("m-3", "Stray", ActorKind.UNSPECIFIED),
  ]) st.Actors[a.actorId] = a;
  st.Tokens["t-1"] = { ID: "t-1", SceneID: "s-1", ActorID: "a-1", X: 1, Y: 1 };
  st.Tokens["t-2"] = { ID: "t-2", SceneID: "s-1", ActorID: "a-2", X: 0, Y: 1 };
  st.Tokens["t-3"] = { ID: "t-3", SceneID: "s-1", ActorID: "a-3", X: 5, Y: 1 };
  st.Tokens["t-m1"] = { ID: "t-m1", SceneID: "s-1", ActorID: "m-1", X: 2, Y: 0 };
  st.Tokens["t-m2"] = { ID: "t-m2", SceneID: "s-1", ActorID: "m-2", X: 2, Y: 1 };
  st.Tokens["t-m3"] = { ID: "t-m3", SceneID: "s-1", ActorID: "m-3", X: 2, Y: 2 };
  return st;
}

const AYLA = { x: 1, y: 1 };
const BRAM = { x: 0, y: 1 };
const CATO = { x: 5, y: 1 };
const GOBLIN = { x: 2, y: 0 };
const BARE = { x: 1, y: 2 };
const WATCHABLE = ["a-1", "a-2", "a-3"];

const ui = (abilityId = "", referenceId?: string, actorId = "a-1"): PlayerUIState => ({
  selectedActorId: actorId, selectedAbilityId: abilityId, doorsArmed: false,
  ...(referenceId === undefined ? {} : { selectedReferenceId: referenceId }),
});

const watched = (me: Me) => (me.role === "player" ? WATCHABLE : undefined);
const wire = (c: ClientCommand) => {
  const { requestId: _, ...rest } = toJson(ClientCommandSchema, c) as Record<string, unknown>;
  return rest;
};

interface Asked { questions: string[]; answer: boolean }
const asks = (answer: boolean): Asked & { confirm: (m: string) => boolean } => {
  const a = { questions: [] as string[], answer, confirm: (m: string) => { a.questions.push(m); return a.answer; } };
  return a;
};

/** click is a board click as app.ts's onCell reads it, with what it sent, asked and repainted. */
function click(st: State, me: Me, u: PlayerUIState, cell: { x: number; y: number }, answer = true) {
  const sent: ClientCommand[] = [];
  const asked = asks(answer);
  let repaints = 0;
  const aimed = aimedAt(st, me, u, watched(me), cell, LIST, LAYOUT);
  if (aimed) {
    sendAimed(st, me, u, aimed, asked.confirm, async (c) => { sent.push(c); return ok(); }, () => { repaints++; });
  } else {
    const cmd = me.role === "player"
      ? playerClickFor(st, me, u, WATCHABLE, cell, LIST, LAYOUT)
      : u.doorsArmed ? null : moveCommandFor(st, me, u, cell, LIST, LAYOUT);
    if (cmd) sent.push(cmd);
  }
  return { sent: sent.map(wire), questions: asked.questions, repaints };
}

/** pressed is a press of the target button aiming at tokenId, with what it sent, asked and repainted. */
function pressed(st: State, me: Me, u: PlayerUIState, tokenId: string, answer: boolean | "nobody" = true) {
  document.body.innerHTML = "";
  const sent: ClientCommand[] = [];
  const asked = asks(answer === true);
  let repaints = 0;
  const switcher = me.role === "player"
    ? { actors: WATCHABLE.map((actorId) => ({ actorId, name: st.Actors[actorId]!.name })), onSwitch: () => {} }
    : undefined;
  const el = renderPlayerPanel(st, me, LIST, u, async (c) => { sent.push(c); return ok(); }, () => { repaints++; }, switcher,
    undefined, undefined, LAYOUT, undefined, answer === "nobody" ? undefined : asked.confirm);
  document.body.appendChild(el);
  const aim = armedAim(st, u.selectedActorId, LIST, PLACES, CATALOGUE, u, false)!;
  const at = aim.tokens.findIndex((t) => t.ID === tokenId);
  Array.from(el.querySelectorAll<HTMLButtonElement>('[data-action="use-ability"]'))[at]!.click();
  return { sent: sent.map(wire), questions: asked.questions, repaints };
}

const targets = (st: State, me: Me, u: PlayerUIState) => {
  document.body.innerHTML = "";
  const el = renderPlayerPanel(st, me, LIST, u, async () => ok(), () => {}, undefined, undefined, undefined, LAYOUT);
  return Array.from(el.querySelectorAll<HTMLButtonElement>('[data-action="use-ability"]')).map((b) => b.textContent ?? "");
};

const use = (targetId: string, abilityId = "hotel", referenceId?: string) =>
  ({ useAbility: { actorId: "a-1", abilityId, targetIds: [targetId], ...(referenceId ? { referenceId } : {}) } });

afterEach(() => {
  document.body.innerHTML = "";
});

// VTT-1313 VTT-1221
test("armedAim answers the armed offer, its reach and the tokens the panel draws a target button for, and nothing unarmed", () => {
  const st = board();
  const aim = armedAim(st, "a-1", LIST, PLACES, CATALOGUE, ui("hotel"), false)!;
  expect([aim.actorId, aim.offer.ability.id, aim.offer.referenceId, aim.reach]).toEqual(["a-1", "hotel", "", 1]);
  expect(aim.tokens.map((t) => t.ID)).toEqual(["t-1", "t-2", "t-m1", "t-m2", "t-m3"]);
  expect(targets(st, PLAYER, ui("hotel"))).toEqual(["Ayla", "Bram", UNNAMED, UNNAMED, UNNAMED]);
  expect(armedAim(st, "a-1", LIST, PLACES, CATALOGUE, ui("golf", "w-mid"), false)!.offer.referenceId).toBe("w-mid");

  expect(armedAim(st, "a-1", LIST, PLACES, CATALOGUE, ui(), false)).toBeUndefined();
  expect(armedAim(st, "a-1", LIST, PLACES, CATALOGUE, ui("golf"), false)).toBeUndefined();
  expect(armedAim(st, "m-1", LIST, PLACES, CATALOGUE, ui("hotel"), false)).toBeUndefined();
  expect(armedAim(st, "nobody", LIST, PLACES, CATALOGUE, ui("hotel"), false)).toBeUndefined();

  const reachless = armedAim(st, "a-1", LIST, PLACES, CATALOGUE, ui("juliet", "w-mid"), false)!;
  expect([reachless.offer.ability.id, reachless.reach, reachless.tokens]).toEqual(["juliet", undefined, []]);
  delete st.Tokens["t-1"];
  const tokenless = armedAim(st, "a-1", LIST, PLACES, CATALOGUE, ui("hotel"), false)!;
  expect([tokenless.reach, tokenless.tokens]).toEqual([1, []]);
});

// VTT-1221 VTT-1312
test("an armed click on a seen square holding one reachable token sends what that token's button sends, and disarms", () => {
  for (const me of ROLES) {
    const st = board(me);
    const u = ui("hotel");
    const byClick = click(st, me, u, GOBLIN);
    expect([me.role, byClick]).toEqual([me.role, { sent: [use("m-1")], questions: [], repaints: 1 }]);
    expect(u.selectedAbilityId).toBe("");
    const v = ui("hotel");
    expect([me.role, pressed(st, me, v, "t-m1")]).toEqual([me.role, byClick]);
    expect(v.selectedAbilityId).toBe("");
  }
});

// VTT-1221
test("an armed click aims through the armed reference", () => {
  const st = board();
  const byClick = click(st, PLAYER, ui("golf", "w-mid"), GOBLIN);
  expect(byClick.sent).toEqual([use("m-1", "golf", "w-mid")]);
  expect(pressed(st, PLAYER, ui("golf", "w-mid"), "t-m1")).toEqual(byClick);
});

// VTT-1221
test("an armed click on the acting actor's own square aims at the acting actor", () => {
  for (const me of ROLES) {
    const u = ui("hotel");
    expect([me.role, click(board(me), me, u, AYLA)]).toEqual([me.role, { sent: [use("a-1")], questions: [], repaints: 1 }]);
    expect(u.selectedAbilityId).toBe("");
  }
});

// VTT-1221 VTT-1310
test("a player's armed click on a watchable party member's square within reach aims at them and switches nothing", () => {
  const st = board();
  const u = ui("hotel");
  expect(playerClickFor(st, PLAYER, u, WATCHABLE, BRAM, LIST, LAYOUT)).toBeNull();
  expect(click(st, PLAYER, u, BRAM)).toEqual({ sent: [use("a-2")], questions: ["Use Hotel on Bram?"], repaints: 1 });
  expect(u.selectedAbilityId).toBe("");
});

// VTT-1222
test("an armed click on a square with no reachable token, or with two, sends nothing and leaves the pair armed", () => {
  for (const me of ROLES) {
    const st = board(me);
    st.Tokens["t-m9"] = { ID: "t-m9", SceneID: "s-1", ActorID: "m-2", X: 2, Y: 2 };
    const u = ui("hotel");
    for (const cell of [BARE, CATO, { x: 2, y: 2 }, { x: 7, y: 3 }]) {
      expect([me.role, cell, click(st, me, u, cell)]).toEqual([me.role, cell, { sent: [], questions: [], repaints: 0 }]);
      expect(aimedAt(st, me, u, watched(me), cell, LIST, LAYOUT)).toBeNull();
    }
    expect(u).toEqual(ui("hotel"));
  }
});

// VTT-1222
test("a player's armed click on the seen square of a watchable party member out of reach switches nothing", () => {
  const st = board();
  expect(playerClickFor(st, PLAYER, ui("hotel"), WATCHABLE, CATO, LIST, LAYOUT)).toBeNull();
  expect(playerClickFor(st, PLAYER, ui(), WATCHABLE, CATO, LIST, LAYOUT)?.command.case).toBe("setViewpoint");
});

// VTT-1222
test("an armed click on a square the window does not see sends nothing and leaves the pair armed", () => {
  for (const me of ROLES) {
    const st = board(me);
    st.Scenes["s-1"]!.Visible = { "1,1": true, "0,1": true };
    const u = ui("hotel");
    for (const cell of [GOBLIN, CATO, BARE]) {
      expect([me.role, cell, click(st, me, u, cell)]).toEqual([me.role, cell, { sent: [], questions: [], repaints: 0 }]);
    }
    expect(u).toEqual(ui("hotel"));
    expect(click(st, me, u, AYLA).sent).toEqual([use("a-1")]);
  }
});

// VTT-1221 VTT-1222
test("an armed click aims only at a token of the scene the board draws", () => {
  for (const me of ROLES) {
    const st = board(me);
    st.Scenes["s-2"] = { ID: "s-2", Name: "Yard", GridWidth: 8, GridHeight: 4 };
    const u = ui("hotel");
    expect(armedAim(st, "a-1", LIST, PLACES, CATALOGUE, u, false)!.tokens.map((t) => t.ID)).toContain("t-m1");
    expect([me.role, click(st, me, u, GOBLIN)]).toEqual([me.role, { sent: [], questions: [], repaints: 0 }]);
    expect(u).toEqual(ui("hotel"));
  }
});

// VTT-888 VTT-1221
test("with the door tool armed an armed pair's click aims at nothing", () => {
  for (const me of [DM, AGENT]) {
    const st = board(me);
    const u = { ...ui("hotel"), doorsArmed: true };
    expect(aimedAt(st, me, u, undefined, GOBLIN, LIST, LAYOUT)).toBeNull();
    expect(click(st, me, u, GOBLIN)).toEqual({ sent: [], questions: [], repaints: 0 });
    expect(u.selectedAbilityId).toBe("hotel");
  }
});

// VTT-1223 VTT-1162
test("with no offered pair armed a player's click on a watchable party member's seen square switches to them", () => {
  const st = board();
  for (const u of [ui(), ui("golf"), ui("golf", "n-hotel"), ui("ghost")]) {
    for (const cell of [BRAM, CATO]) {
      const sent = click(st, PLAYER, u, cell);
      expect([u.selectedAbilityId, cell, sent.sent.map((c) => Object.keys(c))])
        .toEqual([u.selectedAbilityId, cell, [["setViewpoint"]]]);
      expect(sent.questions).toEqual([]);
    }
  }
  expect(click(st, PLAYER, ui(), BRAM).sent).toEqual([{ setViewpoint: { actorId: "a-2" } }]);
});

// VTT-1310
test("a player is asked before a use at another actor of the own team, by the button and by the click alike", () => {
  const st = board();
  for (const aim of [
    (u: PlayerUIState, answer: boolean) => click(st, PLAYER, u, BRAM, answer),
    (u: PlayerUIState, answer: boolean) => pressed(st, PLAYER, u, "t-2", answer),
  ]) {
    const yes = ui("hotel");
    expect(aim(yes, true)).toEqual({ sent: [use("a-2")], questions: ["Use Hotel on Bram?"], repaints: 1 });
    expect(yes.selectedAbilityId).toBe("");
    const no = ui("hotel");
    expect(aim(no, false)).toEqual({ sent: [], questions: ["Use Hotel on Bram?"], repaints: 0 });
    expect(no).toEqual(ui("hotel"));
  }
});

// VTT-1310
test("the question is answered before anything is sent", () => {
  const st = board();
  const u = ui("hotel");
  const order: string[] = [];
  const aimed = aimedAt(st, PLAYER, u, WATCHABLE, BRAM, LIST, LAYOUT)!;
  sendAimed(st, PLAYER, u, aimed, (m) => { order.push(`asked ${m} armed ${u.selectedAbilityId}`); return true; },
    async (c) => { order.push(`sent ${String(c.command.case)}`); return ok(); }, () => { order.push("repainted"); });
  expect(order).toEqual(["asked Use Hotel on Bram? armed hotel", "sent useAbility", "repainted"]);
});

// VTT-1310
test("the question names the ability without its item, by its id when it has no name, and the target as the window names it", () => {
  const st = board();
  expect(click(st, PLAYER, ui("golf", "w-mid"), BRAM).questions).toEqual(["Use Golf on Bram?"]);
  expect(click(st, PLAYER, ui("lima"), BRAM).questions).toEqual(["Use lima on Bram?"]);
  st.Tokens["t-2"] = { ...st.Tokens["t-2"]!, Name: "The Stone", GMName: "Bram in disguise" };
  expect(targets(st, PLAYER, ui("hotel"))[1]).toBe("The Stone");
  expect(click(st, PLAYER, ui("hotel"), BRAM).questions).toEqual(["Use Hotel on The Stone?"]);
});

// VTT-1310
test("a player's press at another actor of the own team with nobody to answer sends nothing", () => {
  const u = ui("hotel");
  expect(pressed(board(), PLAYER, u, "t-2", "nobody")).toEqual({ sent: [], questions: [], repaints: 0 });
  expect(u.selectedAbilityId).toBe("hotel");
  expect(pressed(board(), PLAYER, ui("hotel"), "t-m1", "nobody").sent).toEqual([use("m-1")]);
  const st = board();
  const sent: ClientCommand[] = [];
  const aimed = aimedAt(st, PLAYER, u, WATCHABLE, BRAM, LIST, LAYOUT)!;
  sendAimed(st, PLAYER, u, aimed, undefined, async (c) => { sent.push(c); return ok(); }, () => {});
  expect([sent, u.selectedAbilityId]).toEqual([[], "hotel"]);
});

// VTT-1311
test("no question is asked for the acting actor, for an actor outside the own team, or in a DM's or an agent's window", () => {
  for (const me of ROLES) {
    const st = board(me);
    for (const [tokenId, cell, target] of [
      ["t-1", AYLA, "a-1"], ["t-m1", GOBLIN, "m-1"], ["t-m3", { x: 2, y: 2 }, "m-3"],
    ] as const) {
      const sent = { sent: [use(target)], questions: [], repaints: 1 };
      expect([me.role, tokenId, click(st, me, ui("hotel"), cell, false)]).toEqual([me.role, tokenId, sent]);
      expect([me.role, tokenId, pressed(st, me, ui("hotel"), tokenId, false)]).toEqual([me.role, tokenId, sent]);
    }
  }
  for (const me of [DM, AGENT]) {
    const st = board(me);
    const sent = { sent: [use("a-2")], questions: [], repaints: 1 };
    expect([me.role, click(st, me, ui("hotel"), BRAM, false)]).toEqual([me.role, sent]);
    expect([me.role, pressed(st, me, ui("hotel"), "t-2", false)]).toEqual([me.role, sent]);
  }
});

// VTT-1311
test("a player acting as another party member is asked about the first, and not about the one acting", () => {
  const st = board();
  const u = ui("hotel", undefined, "a-2");
  const own = click(st, PLAYER, u, BRAM, false);
  expect(own).toEqual({ sent: [{ useAbility: { actorId: "a-2", abilityId: "hotel", targetIds: ["a-2"] } }], questions: [], repaints: 1 });
  expect(click(st, PLAYER, ui("hotel", undefined, "a-2"), AYLA, false).questions).toEqual(["Use Hotel on Ayla?"]);
});

// VTT-1221
test("a player's armed click acts as the first watchable party member when none is selected, whoever controls it", () => {
  const st = board(DM);
  const u = ui("hotel", undefined, "");
  const aimed = aimedAt(st, PLAYER, u, WATCHABLE, GOBLIN, LIST, LAYOUT);
  expect(aimed?.aim.actorId).toBe("a-1");
  expect(aimed?.target.ID).toBe("t-m1");
});

// VTT-1311
test("a use aimed at a token whose actor the window does not hold is sent with no question", () => {
  const st = board();
  delete st.Actors["m-1"];
  const u = ui("hotel");
  const aimed = aimedAt(st, PLAYER, u, WATCHABLE, GOBLIN, LIST, LAYOUT)!;
  const sent: ClientCommand[] = [];
  const asked: string[] = [];
  sendAimed(st, PLAYER, u, aimed, (m) => { asked.push(m); return false; }, async (c) => { sent.push(c); return ok(); }, () => {});
  expect(asked).toEqual([]);
  expect(sent.map(wire)).toEqual([{ useAbility: { actorId: "a-1", abilityId: "hotel", targetIds: ["m-1"] } }]);
});

// VTT-1227
test("a pointed target button whose token the board does not draw carries the aim mark alone", () => {
  const root = document.createElement("div");
  const button = document.createElement("button");
  button.dataset["targetToken"] = "t-9";
  const other = document.createElement("div");
  other.className = "token aimable";
  other.dataset["tokenId"] = "t-8";
  root.append(button, other);
  const u = ui("hotel");
  u.pointed = { tokenId: "t-9", onToken: false };
  markAim(root, u);
  expect(button.classList.contains("aim")).toBe(true);
  expect(other.classList.contains("aim")).toBe(false);
  expect(u.pointed).toEqual({ tokenId: "t-9", onToken: false });
});
