import "./support/dom";
import { test, expect, beforeEach } from "bun:test";
import { create, toJson, type MessageInitShape } from "@bufbuild/protobuf";
import { ClientCommandSchema, type ClientCommand, type CommandResult } from "../../contract/gen/ts/vtt/v1/commands_pb";
import { ActorKind, Question_Kind, UseAskedSchema, type QuestionSchema } from "../../contract/gen/ts/vtt/v1/events_pb";
import { newState, type State } from "../src/state";
import type { Ability, Me } from "../src/metadata";
import type { PlayerUIState } from "../src/view/player";
import { offeredAt, offeredTokens, renderQuestion, replyWith, type Asking } from "../src/view/question";
import { held, ok, refused, settle } from "./support/answers";

const PLAYER: Me = { participantId: "p-1", name: "Pat", role: "player" };
const DM: Me = { participantId: "p-dm", name: "Dee", role: "dm" };
const AGENT: Me = { participantId: "p-ag", name: "Agent", role: "agent" };
const SPECTATOR: Me = { participantId: "p-s", name: "Sam", role: "spectator" };
const GOLF: Ability = { id: "golf", name: "Golf", range: 1, maxTargets: 1, usage: { kind: "atWill" } };

// Ayla and Bram are one team, the Ogre is on none the window holds, and the
// Crow has no token.
function table(q: MessageInitShape<typeof QuestionSchema>): State {
  const st = newState();
  st.Scenes["s-1"] = { ID: "s-1", Name: "Hall", GridWidth: 4, GridHeight: 4 };
  for (const [id, name, teamId, kind] of [
    ["a-1", "Ayla", "crew", ActorKind.PARTY_MEMBER], ["a-2", "Bram", "crew", ActorKind.PARTY_MEMBER],
    ["m-1", "Ogre", "", ActorKind.NON_PARTY], ["m-2", "Crow", "", ActorKind.NON_PARTY],
  ] as const) {
    st.Actors[id] = {
      actorId: id, name, moduleId: "", attributes: {}, resources: {}, categories: {}, perValue: {},
      controllerId: "", controllerIds: [], teamId, kind, references: {},
    };
  }
  st.Tokens["t-1"] = { ID: "t-1", SceneID: "s-1", ActorID: "a-1", X: 0, Y: 0 };
  st.Tokens["t-2"] = { ID: "t-2", SceneID: "s-1", ActorID: "a-2", X: 1, Y: 0 };
  st.Tokens["t-m"] = { ID: "t-m", SceneID: "s-1", ActorID: "m-1", X: 2, Y: 0 };
  st.Waiting = create(UseAskedSchema, {
    useId: "use-1", soFar: { actorId: "a-1", abilityId: "golf", targetIds: ["m-1"] },
    question: { ordinal: 2, name: "mike", askedActorId: "a-1", wording: "What then?", ...q },
  });
  return st;
}

let sent: Record<string, unknown>[] = [];
let told: string[] = [];
let asked: string[] = [];
let painted = 0;
beforeEach(() => {
  sent = [];
  told = [];
  asked = [];
  painted = 0;
  document.body.innerHTML = "";
});

const uiOf = (actorId = "a-1", doorsArmed = false): PlayerUIState => ({ selectedActorId: actorId, selectedAbilityId: "", doorsArmed });

function asking(st: State, me = PLAYER, over: Partial<Asking> = {}, answer: () => Promise<CommandResult> = async () => ok()): Asking {
  return {
    st, me, ui: uiOf(), abilities: [GOLF],
    send: (c: ClientCommand) => {
      const { requestId: _, ...rest } = toJson(ClientCommandSchema, c) as Record<string, unknown>;
      sent.push(rest);
      return answer();
    },
    rerender: () => void painted++, notify: (m) => void told.push(m),
    confirm: (m) => {
      asked.push(m);
      return true;
    },
    ...over,
  };
}

function shown(a: Asking): HTMLElement {
  const el = renderQuestion(a)!;
  document.body.replaceChildren(el);
  return el;
}
const press = (el: HTMLElement, text: string) => {
  const b = Array.from(el.querySelectorAll("button")).find((x) => x.textContent === text);
  if (!b) throw new Error(`no button ${text}`);
  b.click();
};
const labels = (el: HTMLElement) => Array.from(el.querySelectorAll("button"), (b) => b.textContent);
const write = (el: HTMLElement, field: string, text: string) => {
  const box = el.querySelector<HTMLInputElement>(`[data-field="${field}"]`)!;
  box.value = text;
  box.dispatchEvent(new Event("input"));
};
const given = () => sent.map((c) => (c["replyToQuestion"] as Record<string, unknown>)["given"]);

const PUSH = { kind: Question_Kind.ONE, options: [{ label: "push", name: "Push back" }, { label: "daze", name: "Daze" }] };

// VTT-1459 VTT-1460
test("the form is drawn for the one watching as the character asked, for the DM and for the agent, and for nobody else", () => {
  const st = table(PUSH);
  for (const [me, actorId, drawn] of [
    [PLAYER, "a-1", true], [PLAYER, "a-2", false], [PLAYER, "", false], [SPECTATOR, "a-1", false],
    [DM, "", true], [AGENT, "a-2", true],
  ] as const) {
    expect([me.role, actorId, renderQuestion(asking(st, me, { ui: uiOf(actorId) })) !== undefined]).toEqual([me.role, actorId, drawn]);
  }
  const ruling = table({ kind: Question_Kind.RULING, askedActorId: "", options: PUSH.options });
  for (const actorId of ["", "a-1"]) expect(renderQuestion(asking(ruling, PLAYER, { ui: uiOf(actorId) }))).toBeUndefined();
  expect(labels(shown(asking(ruling, DM)))).toEqual(["Push back", "Daze", "Break off"]);
  delete st.Waiting;
  expect(renderQuestion(asking(st, DM))).toBeUndefined();
});

test("the form says who uses what, whom it is about and what is asked, in names, and tells the DM who is asked", () => {
  const st = table({ ...PUSH, askedActorId: "a-2", aboutTargetId: "m-1" });
  const texts = (el: HTMLElement) => Array.from(el.querySelectorAll("h3, p"), (n) => n.textContent);
  expect(texts(shown(asking(st, DM)))).toEqual(["Ayla uses Golf", "Asked of Bram.", "About Ogre.", "What then?"]);
  expect(texts(shown(asking(st, PLAYER, { ui: uiOf("a-2"), abilities: [] }))))
    .toEqual(["Ayla uses an ability", "About a creature.", "What then?"]);
  expect(texts(shown(asking(table({ ...PUSH, askedActorId: "" }), DM)))).toEqual(["Ayla uses Golf", "Asked of the DM.", "What then?"]);
});

// VTT-1477
test("one option replies with its label, and a press while the reply is unanswered sends nothing", async () => {
  const h = held();
  const a = asking(table(PUSH), PLAYER, {}, () => h.send(undefined as never));
  const el = shown(a);
  press(el, "Daze");
  press(el, "Push back");
  expect(sent).toEqual([{ replyToQuestion: { useId: "use-1", given: { ordinal: 2, option: "daze" } } }]);
  h.release(refused("no"));
  await settle();
  press(el, "Push back");
  expect(sent).toHaveLength(2);
  h.release();
  await settle();
  press(el, "Push back");
  expect(sent).toHaveLength(2);
});

test("several options are chosen and unchosen, their costs told, and none over the budget may be sent", async () => {
  const st = table({
    kind: Question_Kind.SEVERAL, budget: { value: 3 },
    options: [{ label: "x", name: "Xray", cost: { value: 2 } }, { label: "y", name: "Yankee", cost: { value: 2 } }, { label: "z", name: "Zulu", cost: { value: 1 } }],
  });
  const a = asking(st);
  const reply = (el: HTMLElement) => el.querySelector<HTMLButtonElement>('[data-action="reply"]')!;
  const chosen = (el: HTMLElement) => Array.from(el.querySelectorAll(".sel"), (b) => b.textContent);
  let el = shown(a);
  expect(labels(el)).toEqual(["Xray (2)", "Yankee (2)", "Zulu (1)", "Reply"]);
  expect([el.querySelector("p.hint")!.textContent, reply(el).disabled]).toEqual(["0 of 3 spent.", false]);
  press(el, "Zulu (1)");
  press(el, "Xray (2)");
  expect(painted).toBe(2);
  el = shown(a);
  expect([el.querySelector("p.hint")!.textContent, reply(el).disabled, chosen(el)]).toEqual(["3 of 3 spent.", false, ["Xray (2)", "Zulu (1)"]]);
  press(el, "Yankee (2)");
  el = shown(a);
  expect([el.querySelector("p.hint")!.textContent, reply(el).disabled]).toEqual(["5 of 3 spent.", true]);
  press(el, "Yankee (2)");
  reply(shown(a)).click();
  await settle();
  expect(given()).toEqual([{ ordinal: 2, options: ["x", "z"] }]);
});

// VTT-1477
test("a reply still awaiting its result holds back none to the next question, and its late refusal frees none", async () => {
  const st = table(PUSH);
  const answers: ((r: CommandResult) => void)[] = [];
  const a = asking(st, PLAYER, {}, () => new Promise((r) => answers.push(r)));
  press(shown(a), "Daze");
  st.Waiting!.question!.ordinal = 3;
  press(shown(a), "Push back");
  expect(given()).toEqual([{ ordinal: 2, option: "daze" }, { ordinal: 3, option: "push" }]);
  answers[0]!(refused("no"));
  await settle();
  press(shown(a), "Push back");
  expect(sent).toHaveLength(2);
});

// VTT-1477
test("a reply whose connection failed may be sent again", async () => {
  const wrote = console.error;
  console.error = () => undefined;
  try {
    const a = asking(table(PUSH), PLAYER, {}, async () => {
      throw new Error("the socket closed");
    });
    press(shown(a), "Daze");
    await settle();
    press(shown(a), "Daze");
    await settle();
    expect(sent).toHaveLength(2);
  } finally {
    console.error = wrote;
  }
});

test("nothing chosen may be sent whatever the budget, and options with no cost show none", async () => {
  const st = table({ kind: Question_Kind.SEVERAL, budget: { value: -1 }, options: [{ label: "x", name: "Xray" }] });
  const el = shown(asking(st));
  expect(labels(el)).toEqual(["Xray", "Reply"]);
  press(el, "Reply");
  expect(given()).toEqual([{ ordinal: 2 }]);
});

test("a number is written within its range, and anything else is told the range and sends nothing", async () => {
  const st = table({ kind: Question_Kind.NUMBER, atLeast: { value: 0 }, atMost: { value: 4 } });
  const a = asking(st);
  const el = shown(a);
  const box = el.querySelector<HTMLInputElement>('[data-field="reply-number"]')!;
  expect([box.value, box.min, box.max, el.querySelector("p.hint")!.textContent]).toEqual(["", "0", "4", "From 0 to 4."]);
  for (const text of ["", "-1", "5", "1.5"]) {
    write(el, "reply-number", text);
    press(el, "Reply");
  }
  expect(told).toEqual(Array(4).fill("Choose a number from 0 to 4."));
  expect(sent).toEqual([]);
  for (const text of ["0", "4"]) {
    delete a.ui.replied;
    write(el, "reply-number", text);
    press(el, "Reply");
  }
  expect(given()).toEqual([{ ordinal: 2, number: 0 }, { ordinal: 2, number: 4 }]);
});

// VTT-1476
test("what is written outlives a repaint and a refusal, and is gone at the next question", async () => {
  const st = table({ kind: Question_Kind.TEXT });
  const a = asking(st, PLAYER, {}, async () => refused("Write something."));
  let el = shown(a);
  write(el, "reply-text", "a long tale");
  press(el, "Reply");
  await settle();
  expect(given()).toEqual([{ ordinal: 2, text: "a long tale" }]);
  const box = () => el.querySelector<HTMLTextAreaElement>('[data-field="reply-text"]')!.value;
  el = shown(a);
  expect(box()).toBe("a long tale");
  st.Waiting!.question!.ordinal = 3;
  el = shown(a);
  expect(box()).toBe("");
  write(el, "reply-text", "another");
  st.Waiting!.useId = "use-2";
  el = shown(a);
  expect(box()).toBe("");
});

const TARGETS = { kind: Question_Kind.TARGET, targetIds: ["a-1", "a-2", "m-1", "m-2"], aimsAtEnemy: true };

// VTT-1475
test("a player is asked before another of the own team is chosen where an enemy could be, by the button and by the board", async () => {
  const st = table(TARGETS);
  let yes = false;
  const a = asking(st, PLAYER, { confirm: (m) => {
    asked.push(m);
    return yes;
  } });
  const el = shown(a);
  press(el, "Bram");
  replyWith(a, st.Tokens["t-2"]!);
  expect(asked).toEqual(["Choose Bram?", "Choose Bram?"]);
  expect(sent).toEqual([]);
  yes = true;
  press(el, "Bram");
  delete a.ui.replied;
  replyWith(a, st.Tokens["t-2"]!);
  expect(given()).toEqual([{ ordinal: 2, targetId: "a-2" }, { ordinal: 2, targetId: "a-2" }]);
});

// VTT-1475 VTT-1477
test("another of the own team is not asked about again while the reply is unanswered", async () => {
  const a = asking(table({ kind: Question_Kind.TARGET, targetIds: ["a-2"], aimsAtEnemy: true }), PLAYER, {}, () => new Promise(() => undefined));
  press(shown(a), "Bram");
  press(shown(a), "Bram");
  await settle();
  expect(asked).toHaveLength(1);
  expect(sent).toHaveLength(1);
});

// VTT-1475
test("no question is asked about the character asked, one outside the team, a choice that reaches no enemy, or by the DM", async () => {
  for (const [q, me, token] of [
    [TARGETS, PLAYER, "t-1"], [TARGETS, PLAYER, "t-m"], [{ ...TARGETS, aimsAtEnemy: false }, PLAYER, "t-2"],
    [TARGETS, DM, "t-2"], [TARGETS, AGENT, "t-2"],
  ] as const) {
    const st = table(q);
    replyWith(asking(st, me), st.Tokens[token]!);
    await settle();
  }
  expect(asked).toEqual([]);
  expect(given().map((g) => (g as { targetId: string }).targetId)).toEqual(["a-1", "m-1", "a-2", "a-2", "a-2"]);
});

test("each offered target has a button in names, linked to its token, and one with no token can still be chosen", async () => {
  const st = table(TARGETS);
  expect(labels(shown(asking(st)))).toEqual(["Ayla", "Bram", "a creature", "a creature"]);
  const el = shown(asking(st, DM));
  expect(Array.from(el.querySelectorAll<HTMLElement>("button"), (b) => [b.textContent, b.dataset["targetToken"]]))
    .toEqual([["Ayla", "t-1"], ["Bram", "t-2"], ["Ogre", "t-m"], ["Crow", undefined], ["Break off", undefined]]);
  press(el, "Crow");
  expect(given()).toEqual([{ ordinal: 2, targetId: "m-2" }]);
});

// VTT-1474 VTT-1227
test("an offered actor with tokens on two scenes is named and linked by the one the board draws", () => {
  const st = table({ kind: Question_Kind.TARGET, targetIds: ["m-1"], aboutTargetId: "m-1" });
  const here = st.Tokens["t-m"]!;
  delete st.Tokens["t-m"];
  st.Scenes["s-0"] = { ID: "s-0", Name: "Yard", GridWidth: 4, GridHeight: 4 };
  st.Tokens["t-0"] = { ID: "t-0", SceneID: "s-0", ActorID: "m-1", X: 0, Y: 0, Name: "Old name" };
  st.Tokens["t-m"] = { ...here, Name: "New name" };
  const el = shown(asking(st));
  const b = el.querySelector<HTMLElement>("[data-target-token]")!;
  expect([b.dataset["targetToken"], b.textContent]).toEqual(["t-m", "New name"]);
  expect(el.textContent).toContain("About New name.");
  expect(offeredAt(st, PLAYER, uiOf(), { x: 2, y: 0 })?.ID).toBe("t-m");
});

// VTT-1473 VTT-1474
test("the board marks the offered tokens, and a click takes the one offered token on a square in sight", () => {
  const st = table({ ...TARGETS, targetIds: ["a-2", "m-1"] });
  const marks = (me: Me, ui: PlayerUIState) => {
    const ids = offeredTokens(st, me, ui);
    return ids && [...ids].sort();
  };
  expect(marks(PLAYER, uiOf())).toEqual(["t-2", "t-m"]);
  expect(marks(DM, uiOf(""))).toEqual(["t-2", "t-m"]);
  expect(marks(PLAYER, uiOf("a-2"))).toBeUndefined();
  expect(marks(DM, uiOf("", true))).toBeUndefined();

  const at = (x: number, y: number) => offeredAt(st, PLAYER, uiOf(), { x, y })?.ID;
  expect([at(1, 0), at(2, 0), at(0, 0), at(3, 3)]).toEqual(["t-2", "t-m", undefined, undefined]);
  st.Scenes["s-1"]!.Visible = { "2,0": true };
  expect([at(1, 0), at(2, 0)]).toEqual([undefined, "t-m"]);
  st.Tokens["t-2"]!.X = 2;
  expect(at(2, 0)).toBeUndefined();
  st.Tokens["t-2"]!.SceneID = "s-0";
  expect(at(2, 0)).toBe("t-m");

  const other = table(PUSH);
  expect(offeredTokens(other, PLAYER, uiOf())).toBeUndefined();
});

// VTT-1478
test("the DM and the agent break a use off after being asked, and a player is shown no way to", () => {
  for (const me of [DM, AGENT]) {
    const el = shown(asking(table(PUSH), me));
    press(el, "Break off");
    shown(asking(table(PUSH), me, { confirm: () => false })).querySelector<HTMLElement>('[data-action="break-off-use"]')!.click();
  }
  expect(asked).toEqual(Array(2).fill("Break off Golf, used by Ayla? Nothing comes of it."));
  expect(sent).toEqual(Array(2).fill({ breakOffUse: { useId: "use-1" } }));
  expect(shown(asking(table(PUSH))).querySelector('[data-action="break-off-use"]')).toBeNull();
});
