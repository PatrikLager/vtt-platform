import "./support/dom";
import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { boot } from "../src/app";
import { boardCamera, CELL } from "../src/view/spectator";
import { NOVEMBER, abilityRefs } from "./support/held";

// Independent QA of the form that replies to an open question, over the whole
// window: boot() with a fake socket and fake HTTP answers.

type Json = Record<string, unknown>;
type Role = "dm" | "agent" | "player" | "spectator";

const WIN = window as unknown as { confirm: unknown };
const G = globalThis as unknown as Record<string, unknown>;
const real = { fetch: G.fetch, WebSocket: G.WebSocket, confirm: WIN.confirm };
const globalConfirm = G.confirm;

const page = (globalThis as unknown as {
  happyDOM: { setURL(u: string): void };
}).happyDOM;

class FakeSocket {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSING = 2;
  static readonly CLOSED = 3;
  static all: FakeSocket[] = [];
  readyState = 0;
  sent: string[] = [];
  onopen: (() => void) | null = null;
  onmessage: ((e: { data: string }) => void) | null = null;
  onclose: ((e: { code: number; reason: string }) => void) | null = null;
  onerror: (() => void) | null = null;
  constructor(readonly url: string) {
    FakeSocket.all.push(this);
  }
  send(s: string): void {
    this.sent.push(s);
  }
  close(): void {
    this.readyState = 3;
  }
}

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  FakeSocket.all = [];
  page.setURL("http://localhost/");
});

afterEach(() => {
  G.fetch = real.fetch;
  G.WebSocket = real.WebSocket;
  WIN.confirm = real.confirm;
  G.confirm = globalConfirm;
  localStorage.clear();
  sessionStorage.clear();
  document.body.replaceChildren();
});

async function settle(): Promise<void> {
  for (let i = 0; i < 6; i++) await new Promise((r) => setTimeout(r, 0));
}

// ---- the world ----------------------------------------------------------

const SHOVE = {
  id: "ab-shove", name: "Shove", range: 9, maxTargets: 1,
  usage: { kind: "atWill" }, aimAt: ["own_team", "allied", "neutral", "enemy"],
};

const PARTY = "ACTOR_KIND_PARTY_MEMBER";
const CREW: [string, string, string, number, number][] = [
  ["ac-ada", "Ada", "p-1", 1, 1],
  ["ac-bo", "Bo", "p-1", 2, 1],
  ["ac-cy", "Cy", "p-2", 3, 1],
];
const OTHERS: [string, string, number, number][] = [
  ["ac-kilo", "Kilo", 1, 3],
  ["ac-lima", "Lima", 4, 4],
  ["ac-mike", "Mike", 4, 4],
  ["ac-oscar", "Oscar", 6, 6],
];

interface WorldOpts {
  secondScene?: boolean;
  door?: boolean;
  visible?: string[];
}

/** The log every window folds: three of the crew, four others, one unplaced. */
function world(o: WorldOpts = {}): Json[] {
  const scene = (sceneId: string, name: string, tiles?: Json): Json => ({
    sceneCreated: {
      sceneId, name, gridWidth: 8, gridHeight: 8, ...(tiles ? { tiles } : {}),
    },
  });
  const door = o.door ? { "1,3": { kind: "door", material: "oak", art: "" } } : undefined;
  const log: Json[] = [
    { sessionStarted: { name: "Evening" } },
    ...(o.secondScene ? [scene("sc-1", "Cellar")] : []),
    scene("sc-2", "Hall", door),
    { teamAdded: { teamId: "tm-crew", name: "Crew" } },
  ];
  for (const [actorId, name, who, x, y] of CREW) {
    log.push(
      { actorAdded: { actor: {
        actorId, name, kind: PARTY, teamId: "tm-crew", references: abilityRefs(SHOVE.id),
      } } },
      { actorControlGranted: { actorId, participantId: who, kind: PARTY } },
      { tokenPlaced: {
        tokenId: `tk-${actorId}`, sceneId: "sc-2", actorId, position: { x, y },
      } },
    );
  }
  for (const [actorId, name, x, y] of OTHERS) {
    log.push(
      { actorAdded: { actor: { actorId, name, kind: "ACTOR_KIND_NON_PARTY" } } },
      { tokenPlaced: {
        tokenId: `tk-${actorId}`, sceneId: "sc-2", actorId, position: { x, y },
      } },
    );
  }
  log.push({ actorAdded: { actor: {
    actorId: "ac-papa", name: "Papa", kind: "ACTOR_KIND_NON_PARTY",
  } } });
  if (o.visible) log.push({ sceneSeen: { sceneId: "sc-2", visible: o.visible } });
  return log;
}

// ---- questions ----------------------------------------------------------

const KINDS = ["one", "several", "number", "target", "ruling", "text"] as const;
type Kind = (typeof KINDS)[number];

const BODY: Record<Kind, Json> = {
  one: { kind: "KIND_ONE", name: "way", options: [
    { label: "lb-left", name: "To the left" }, { label: "lb-right", name: "To the right" },
  ] },
  several: { kind: "KIND_SEVERAL", budget: { value: 3 }, options: [
    { label: "lb-red", name: "Red", cost: { value: 1 } },
    { label: "lb-green", name: "Green", cost: { value: 2 } },
    { label: "lb-blue", name: "Blue", cost: { value: 2 } },
  ] },
  number: { kind: "KIND_NUMBER", name: "many", atLeast: { value: 2 }, atMost: { value: 5 } },
  target: { kind: "KIND_TARGET", name: "whom", targetIds: ["ac-kilo", "ac-ada"] },
  ruling: { kind: "KIND_RULING", name: "rule", options: [
    { label: "lb-yes", name: "It holds" }, { label: "lb-no", name: "It gives" },
  ] },
  text: { kind: "KIND_TEXT", name: "say" },
};

const WORDING = "What now, Tango?";

interface AskOpts {
  useId?: string;
  ordinal?: number;
  asked?: string;
  more?: Json;
  by?: string;
}

function ask(kind: Kind, o: AskOpts = {}): Json {
  const asked = o.asked ?? (kind === "ruling" ? "" : "ac-ada");
  return { useAsked: {
    useId: o.useId ?? "us-1",
    soFar: {
      actorId: o.by ?? "ac-ada", abilityId: SHOVE.id, targetIds: ["ac-kilo"],
      useId: o.useId ?? "us-1",
    },
    question: {
      ordinal: o.ordinal ?? 1, wording: WORDING, ...BODY[kind],
      ...(asked ? { askedActorId: asked } : {}), ...o.more,
    },
  } };
}

// ---- the window ---------------------------------------------------------

interface Win {
  root: HTMLElement;
  asked: string[];
  answer: { yes: boolean };
  log(...payloads: Json[]): Promise<void>;
  frame(...fs: Json[]): Promise<void>;
  watch(actorId: string, log: Json[]): Promise<void>;
  sent(): Json[];
  result(r: Json): Promise<void>;
  /** Drop the connection, press Reconnect and open the new one. */
  redial(): Promise<void>;
}

interface OpenOpts {
  watching?: string;
  log?: Json[];
}

async function open(role: Role, o: OpenOpts = {}): Promise<Win> {
  const me = { participantId: role === "player" ? "p-1" : "p-x", name: "Me", role };
  const routes: Json = {
    "/api/me": me,
    "/api/ruleset": {
      id: "r", name: "R", abilities: [SHOVE], conditions: [], resources: [],
      properties: [], sheet: [], forms: [], catalogue: [], places: [NOVEMBER], charts: [],
    },
    "/api/adventures": { adventures: [] },
    "/api/maps": { maps: [], cellPx: 64 },
    "/api/participants": [{ participantId: "p-1", name: "Pia", role: "player" }],
  };
  G.fetch = async (input: unknown): Promise<Response> => {
    const path = new URL(String(input), "http://localhost/").pathname;
    if (!(path in routes)) return new Response("", { status: 404 });
    return new Response(JSON.stringify(routes[path]), {
      status: 200, headers: { "content-type": "application/json" },
    });
  };
  G.WebSocket = FakeSocket;
  FakeSocket.all = [];
  const asked: string[] = [];
  const answer = { yes: true };
  const confirm = (q: string): boolean => {
    asked.push(q);
    return answer.yes;
  };
  WIN.confirm = confirm;
  G.confirm = confirm;
  localStorage.setItem("vtt.token", "tok");
  const root = document.createElement("div");
  document.body.replaceChildren(root);
  boot(root);
  await settle();
  const sock = (): FakeSocket => FakeSocket.all.at(-1)!;
  sock().readyState = 1;
  sock().onopen?.();
  let seq = 0;
  const give = (f: Json): void => sock().onmessage?.({ data: JSON.stringify(f) });
  const event = (p: Json): void => {
    seq += 1;
    give({ event: {
      eventId: `e-${seq}`, sequence: String(seq), sessionId: "s-1",
      actorRole: "dm", participantId: "p-dm", ...p,
    } });
  };
  const w: Win = {
    root, asked, answer,
    log: async (...ps) => {
      ps.forEach(event);
      await settle();
    },
    frame: async (...fs) => {
      fs.forEach(give);
      await settle();
    },
    watch: async (actorId, log) => {
      give({ viewpointChanged: actorId ? { actorId } : {} });
      seq = 0;
      log.forEach(event);
      await settle();
    },
    sent: () => FakeSocket.all.flatMap((x) => x.sent).map((s) => {
      const c = JSON.parse(s) as Json;
      delete c.requestId;
      return c;
    }),
    result: async (r) => {
      const last = JSON.parse(sock().sent.at(-1)!) as { requestId: string };
      give({ result: { requestId: last.requestId, ...r } });
      await settle();
    },
    redial: async () => {
      sock().readyState = 3;
      sock().onclose?.({ code: 1006, reason: "" });
      await settle();
      root.querySelector<HTMLElement>(".reconnect")!.click();
      await settle();
      sock().readyState = 1;
      sock().onopen?.();
      give({ catchUpHead: { headSequence: String(seq) } });
      give({ presenceSnapshot: {} });
      await settle();
    },
  };
  const log = o.log ?? world();
  give({ catchUpHead: { headSequence: String(log.length) } });
  give({ presenceSnapshot: {} });
  if (role === "player" || role === "spectator") {
    give({ watchableChanged: {
      actors: CREW.filter((c) => role === "spectator" || c[2] === "p-1")
        .map(([actorId, name]) => ({ actorId, name, abilityIds: [SHOVE.id] })),
      ...(role === "spectator" ? { controlsNoPartyMember: true } : {}),
    } });
    give({ viewpointChanged: { actorId: o.watching ?? "ac-ada" } });
  }
  await w.log(...log);
  return w;
}

// ---- reading and driving it ----------------------------------------------

const form = (w: Win): HTMLElement | null => w.root.querySelector(".question");

function buttons(w: Win, action: string): HTMLButtonElement[] {
  const all = w.root.querySelectorAll<HTMLButtonElement>(
    `.question [data-action="${action}"]`,
  );
  return Array.from(all);
}

async function press(w: Win, action: string, label = ""): Promise<void> {
  const b = buttons(w, action).find((x) => (x.textContent ?? "").startsWith(label));
  if (!b) throw new Error(`no ${action} button reading ${label}`);
  b.click();
  await settle();
}

type Box = HTMLInputElement | HTMLTextAreaElement;

function box(w: Win, field: string): Box {
  const el = w.root.querySelector<Box>(`.question [data-field="${field}"]`);
  if (!el) throw new Error(`no ${field} box`);
  return el;
}

async function type(w: Win, field: string, text: string): Promise<void> {
  const el = box(w, field);
  el.focus();
  el.value = text;
  el.dispatchEvent(new Event("input", { bubbles: true }));
  await settle();
}

async function clickCell(w: Win, x: number, y: number): Promise<void> {
  const cam = boardCamera(8, 8);
  w.root.querySelector(".grid")!.dispatchEvent(new MouseEvent("click", {
    clientX: cam.offsetX + (x + 0.5) * CELL * cam.scale,
    clientY: cam.offsetY + (y + 0.5) * CELL * cam.scale, bubbles: true,
  }));
  await settle();
}

const marks = (w: Win): string[] =>
  Array.from(w.root.querySelectorAll<HTMLElement>(".token.aimable"))
    .map((t) => t.dataset.tokenId ?? "").sort();
const targets = (w: Win): string[] =>
  buttons(w, "reply").map((b) => b.dataset.targetToken ?? "").sort();

const replied = (given: Json, useId = "us-1", ordinal = 1): Json => ({
  replyToQuestion: { useId, given: { ordinal, ...given } },
});
const ends: [string, Json][] = [
  ["answered by somebody else", { useReplied: {
    useId: "us-1", given: { ordinal: 1, name: "say", text: "theirs" },
  } }],
  ["broken off", { useBrokenOff: { useId: "us-1" } }],
  ["closed", { questionClosed: { useId: "us-1" } }],
];
const end = (useId: string): Json => ({ useBrokenOff: { useId } });


const toast = (w: Win): string => w.root.querySelector(".toast")?.textContent ?? "";
const feed = (w: Win): string => w.root.querySelector(".feed")?.textContent ?? "";
const chosen = (w: Win): string[] =>
  buttons(w, "choose").filter((b) => b.classList.contains("sel"))
    .map((b) => b.textContent ?? "");

/** A whole valid reply of each kind, and what it gives. */
const GIVE: Record<Kind, { by: (w: Win) => Promise<void>; given: Json }> = {
  one: { by: (w) => press(w, "reply", "To the right"), given: { option: "lb-right" } },
  several: {
    by: async (w) => {
      await press(w, "choose", "Red");
      await press(w, "choose", "Green");
      await press(w, "reply");
    },
    given: { options: ["lb-red", "lb-green"] },
  },
  number: {
    by: async (w) => {
      await type(w, "reply-number", "4");
      await press(w, "reply");
    },
    given: { number: 4 },
  },
  target: { by: (w) => press(w, "reply", "Ada"), given: { targetId: "ac-ada" } },
  ruling: { by: (w) => press(w, "reply", "It gives"), given: { option: "lb-no" } },
  text: {
    by: async (w) => {
      await type(w, "reply-text", "Echo & <b>\nFoxtrot");
      await press(w, "reply");
    },
    given: { text: "Echo & <b>\nFoxtrot" },
  },
};

describe("who is shown the form, and what it sends", () => {
  for (const kind of KINDS) {
    for (const role of ["dm", "agent"] as const) {
      // VTT-1448 VTT-1449 VTT-1460
      test(`the ${role}'s console replies to a question of kind ${kind}`, async () => {
        const w = await open(role);
        expect(form(w)).toBeNull();
        await w.log(ask(kind));
        expect(w.root.querySelectorAll(".dm .question")).toHaveLength(1);
        expect(w.root.querySelectorAll(".question")).toHaveLength(1);
        expect(form(w)!.textContent).toContain(WORDING);
        await GIVE[kind].by(w);
        expect(w.sent()).toEqual([replied(GIVE[kind].given)]);
        expect(w.asked).toEqual([]);
      });
    }

    if (kind !== "ruling") {
      // VTT-1448 VTT-1459
      test(`the player watching the character asked replies, ${kind}`, async () => {
        const w = await open("player");
        await w.log(ask(kind));
        expect(w.root.querySelectorAll(".player .question")).toHaveLength(1);
        expect(form(w)!.textContent).toContain(WORDING);
        expect(buttons(w, "break-off-use")).toEqual([]);
        await GIVE[kind].by(w);
        expect(w.sent()).toEqual([replied(GIVE[kind].given)]);
      });
    }

    // VTT-1448 VTT-1459
    test(`a player watching another character has no form, ${kind}`, async () => {
      const w = await open("player", { watching: "ac-bo" });
      await w.log(ask(kind, { asked: "ac-ada" }));
      expect(feed(w)).toContain(WORDING);
      expect(form(w)).toBeNull();
      expect(w.root.querySelector('[data-action="reply"]')).toBeNull();
      expect(marks(w)).toEqual([]);
    });

    // VTT-1449 VTT-1459
    test(`a question to the DM gives a player no form, ${kind}`, async () => {
      const w = await open("player");
      const q = ask(kind, { asked: "", more: { askedActorId: "" } });
      await w.log(q);
      expect(feed(w)).toContain(WORDING);
      expect(form(w)).toBeNull();
      expect(marks(w)).toEqual([]);
    });

    // VTT-1448 VTT-1459
    test(`a spectator has no form, ${kind}`, async () => {
      const w = await open("spectator");
      await w.log(ask(kind, { asked: "ac-ada" }));
      expect(feed(w)).toContain(WORDING);
      expect(form(w)).toBeNull();
      expect(w.root.querySelector('[data-action="reply"]')).toBeNull();
      expect(marks(w)).toEqual([]);
    });
  }

  // VTT-1459
  test("the form follows a player switching between two characters", async () => {
    const w = await open("player", { watching: "ac-bo" });
    const log = [...world(), ask("one")];
    await w.log(ask("one"));
    expect(form(w)).toBeNull();
    await w.watch("ac-ada", log);
    expect(buttons(w, "reply")).toHaveLength(2);
    await w.watch("ac-bo", log);
    expect(form(w)).toBeNull();
    await w.watch("ac-ada", log);
    await press(w, "reply", "To the left");
    expect(w.sent()).toEqual([replied({ option: "lb-left" })]);
  });

  // VTT-1460
  test("the DM is shown who is asked", async () => {
    const w = await open("dm");
    await w.log(ask("one", { asked: "ac-bo" }));
    expect(form(w)!.textContent).toContain("Bo");
  });

  // VTT-1459 VTT-1460
  for (const role of ["player", "dm"] as const) {
    test(`the ${role}'s window holds the form after a log ending in it`, async () => {
      const w = await open(role, { log: [...world(), ask("number", { ordinal: 2 })] });
      await GIVE.number.by(w);
      expect(w.sent()).toEqual([replied({ number: 4 }, "us-1", 2)]);
    });
  }
});

describe("a question ends", () => {
  for (const [how, entry] of ends) {
    // VTT-1459
    test(`${how}: the form is gone, and the next one starts empty`, async () => {
      const w = await open("player");
      await w.log(ask("text"));
      await type(w, "reply-text", "half a thought");
      await w.log(entry);
      expect(form(w)).toBeNull();
      await w.log(ask("text", { ordinal: 2 }));
      expect(box(w, "reply-text").value).toBe("");
    });
  }

  // VTT-1476
  test("a number and the options chosen are gone at the next question", async () => {
    const w = await open("dm");
    await w.log(ask("number"));
    await type(w, "reply-number", "3");
    await w.log(end("us-1"), ask("number", { ordinal: 2 }));
    expect(box(w, "reply-number").value).toBe("");
    await w.log(end("us-1"), ask("several", { ordinal: 3 }));
    await press(w, "choose", "Red");
    expect(chosen(w)).toEqual(["Red (1)"]);
    await w.log(end("us-1"), ask("several", { ordinal: 4 }));
    expect(chosen(w)).toEqual([]);
  });

  // VTT-1476
  test("a later use's question starts empty", async () => {
    const w = await open("player");
    await w.log(ask("text"));
    await type(w, "reply-text", "half");
    await w.log(end("us-1"), ask("text", { useId: "us-2" }));
    expect(box(w, "reply-text").value).toBe("");
    await type(w, "reply-text", "whole");
    await press(w, "reply");
    expect(w.sent()).toEqual([replied({ text: "whole" }, "us-2")]);
  });

  // VTT-1473
  test("a target question that ends takes its marks with it", async () => {
    for (const [, entry] of ends) {
      const w = await open("player");
      await w.log(ask("target"));
      expect(marks(w)).toEqual(["tk-ac-ada", "tk-ac-kilo"]);
      await w.log(entry);
      expect(marks(w)).toEqual([]);
      await clickCell(w, 1, 3);
      expect(w.sent().filter((c) => "replyToQuestion" in c)).toEqual([]);
    }
  });
});

describe("a repaint and a refusal keep what was written", () => {
  for (const role of ["player", "dm"] as const) {
    // VTT-1476
    test(`${role}: another entry leaves the text, its caret and focus`, async () => {
      const w = await open(role);
      await w.log(ask("text"));
      await type(w, "reply-text", "Golf Hotel India");
      const before = box(w, "reply-text");
      before.setSelectionRange(5, 10, "backward");
      await w.log({ narrationAdded: { text: "A bell rings." } });
      const after = box(w, "reply-text");
      expect(feed(w)).toContain("A bell rings.");
      expect(after.value).toBe("Golf Hotel India");
      expect(document.activeElement === after).toBe(true);
      expect([after.selectionStart, after.selectionEnd]).toEqual([5, 10]);
      await press(w, "reply");
      expect(w.sent()).toEqual([replied({ text: "Golf Hotel India" })]);
    });

    // VTT-1476
    test(`${role}: another entry leaves the number and the options`, async () => {
      const w = await open(role);
      await w.log(ask("number"));
      await type(w, "reply-number", "3");
      await w.log({ narrationAdded: { text: "A bell rings." } });
      expect(box(w, "reply-number").value).toBe("3");
      expect(document.activeElement === box(w, "reply-number")).toBe(true);
      await w.log(end("us-1"), ask("several", { ordinal: 2 }));
      await press(w, "choose", "Green");
      await press(w, "choose", "Red");
      await w.log({ narrationAdded: { text: "Another." } });
      expect(chosen(w)).toEqual(["Red (1)", "Green (2)"]);
    });
  }

  for (const kind of ["text", "number", "several"] as const) {
    // VTT-1459 VTT-1476 VTT-1477
    test(`a refusal is shown, keeps the reply and lets it be sent again, ${kind}`, async () => {
      const w = await open("player");
      await w.log(ask(kind));
      await GIVE[kind].by(w);
      await w.result({ ok: false, error: "That does not fit here." });
      expect(toast(w)).toBe("That does not fit here.");
      if (kind === "text") expect(box(w, "reply-text").value).toBe(GIVE.text.given.text as string);
      if (kind === "number") expect(box(w, "reply-number").value).toBe("4");
      if (kind === "several") expect(chosen(w)).toEqual(["Red (1)", "Green (2)"]);
      await press(w, "reply");
      const one = replied(GIVE[kind].given);
      expect(w.sent()).toEqual([one, one]);
    });
  }

  for (const kind of KINDS) {
    // VTT-1477
    test(`while a reply is unanswered no second is sent, ${kind}`, async () => {
      const w = await open("dm");
      await w.log(ask(kind));
      await GIVE[kind].by(w);
      for (const b of buttons(w, "reply")) b.click();
      await w.log({ narrationAdded: { text: "A bell rings." } });
      for (const b of buttons(w, "reply")) b.click();
      if (kind === "target") await clickCell(w, 1, 3);
      expect(w.sent()).toEqual([replied(GIVE[kind].given)]);
    });
  }

  for (const [what, r] of [
    ["an acceptance", { ok: true }], ["a refusal", { ok: false, error: "Late." }],
  ] as const) {
    // The contract orders no result against the entries its command made.
    // VTT-1476
    test(`${what} that comes after the next question wipes nothing of it`, async () => {
      for (const kind of ["text", "number", "several"] as const) {
        const w = await open("player");
        await w.log(ask(kind));
        await GIVE[kind].by(w);
        await w.log(
          { useReplied: { useId: "us-1", given: { ordinal: 1, ...GIVE[kind].given } } },
          ask(kind, { ordinal: 2 }),
        );
        if (kind === "several") await press(w, "choose", "Blue");
        else await type(w, `reply-${kind}`, "5");
        await w.result(r);
        if (kind === "several") expect(chosen(w)).toEqual(["Blue (2)"]);
        else expect(box(w, `reply-${kind}`).value).toBe("5");
        await press(w, "reply");
        expect(w.sent()).toHaveLength(2);
      }
    });
  }

  // VTT-1459 VTT-1477
  test("a connection lost with a reply unanswered lets it be sent again", async () => {
    const w = await open("player");
    await w.log(ask("text"));
    await GIVE.text.by(w);
    await w.redial();
    expect(box(w, "reply-text").value).toBe(GIVE.text.given.text as string);
    await press(w, "reply");
    const one = replied(GIVE.text.given);
    expect(w.sent()).toEqual([one, one]);
  });
});

describe("a number", () => {
  const cases: [number, number, string, number | null][] = [
    [2, 5, "", null], [2, 5, "1", null], [2, 5, "6", null], [2, 5, "3.5", null],
    [2, 5, "2", 2], [2, 5, "5", 5],
    [-5, -2, "-5", -5], [-5, -2, "-2", -2], [-5, -2, "2", null], [-5, -2, "-6", null],
    [-5, -2, "", null], [-5, -2, "0", null],
    [-1, 3, "0", 0], [-1, 3, "", null], [-1, 3, "0.5", null],
    [0, 0, "0", 0], [0, 0, "", null], [0, 0, "1", null],
    [4, 4, "4", 4], [4, 4, "5", null],
  ];
  for (const [lo, hi, typed, want] of cases) {
    test(`"${typed}" in ${lo} to ${hi} sends ${want ?? "nothing"}`, async () => {
      const w = await open("player");
      await w.log(ask("number", { more: { atLeast: { value: lo }, atMost: { value: hi } } }));
      await type(w, "reply-number", typed);
      await press(w, "reply");
      expect(w.sent()).toEqual(want === null ? [] : [replied({ number: want })]);
      if (want === null) expect(toast(w)).not.toBe("");
      // A box that holds what was typed, whatever became of it.
      expect(box(w, "reply-number").value).toBe(typed);
    });
  }
});

describe("several options", () => {
  test("nothing chosen is a reply that chooses nothing", async () => {
    const w = await open("player");
    await w.log(ask("several"));
    await press(w, "reply");
    expect(w.sent()).toEqual([replied({})]);
  });

  test("a second press takes an option back", async () => {
    const w = await open("player");
    await w.log(ask("several"));
    await press(w, "choose", "Red");
    await press(w, "choose", "Blue");
    await press(w, "choose", "Red");
    expect(chosen(w)).toEqual(["Blue (2)"]);
    await press(w, "reply");
    expect(w.sent()).toEqual([replied({ options: ["lb-blue"] })]);
  });

  test("a choice over the budget is not sent, and one at it is", async () => {
    const w = await open("player");
    await w.log(ask("several"));
    for (const o of ["Red", "Green", "Blue"]) await press(w, "choose", o);
    await press(w, "reply");
    expect(w.sent()).toEqual([]);
    await press(w, "choose", "Green");
    await press(w, "reply");
    expect(w.sent()).toEqual([replied({ options: ["lb-red", "lb-blue"] })]);
  });

  test("a budget of zero takes an option that costs nothing, and no other", async () => {
    const w = await open("player");
    await w.log(ask("several", { more: { budget: {}, options: [
      { label: "lb-a", name: "Alfa", cost: {} },
      { label: "lb-b", name: "Bravo", cost: { value: 1 } },
    ] } }));
    await press(w, "choose", "Bravo");
    await press(w, "reply");
    expect(w.sent()).toEqual([]);
    await press(w, "choose", "Bravo");
    await press(w, "choose", "Alfa");
    await press(w, "reply");
    expect(w.sent()).toEqual([replied({ options: ["lb-a"] })]);
  });
});

const offer = (ids: string[], o: AskOpts = {}): Json =>
  ask("target", { ...o, more: { targetIds: ids, ...o.more } });

describe("targets on the board", () => {
  for (const role of ["player", "dm", "agent"] as const) {
    // VTT-1473 VTT-1474
    test(`${role}: the marks are the buttons, and a click is a press`, async () => {
      const w = await open(role);
      await w.log(offer(["ac-kilo", "ac-bo", "ac-oscar"]));
      const want = ["tk-ac-bo", "tk-ac-kilo", "tk-ac-oscar"];
      expect(targets(w)).toEqual(want);
      expect(marks(w)).toEqual(want);
      await clickCell(w, 6, 6);
      expect(w.sent()).toEqual([replied({ targetId: "ac-oscar" })]);
      await w.result({ ok: false, error: "No." });
      buttons(w, "reply").find((b) => b.dataset.targetToken === "tk-ac-oscar")!.click();
      await settle();
      expect(w.sent()).toHaveLength(2);
      expect(w.sent()[1]).toEqual(w.sent()[0]!);
    });
  }

  // VTT-1474
  test("a square of two offered tokens replies nothing, of one offered replies", async () => {
    for (const both of [true, false]) {
      const w = await open("dm");
      await w.log(offer(both ? ["ac-lima", "ac-mike"] : ["ac-mike"]));
      await clickCell(w, 4, 4);
      expect(w.sent()).toEqual(both ? [] : [replied({ targetId: "ac-mike" })]);
      await w.result({ ok: false, error: "No." }).catch(() => {});
      await press(w, "reply", "Mike");
      expect(w.sent().at(-1)).toEqual(replied({ targetId: "ac-mike" }));
    }
  });

  test("a click on a token not offered replies nothing", async () => {
    for (const role of ["player", "dm"] as const) {
      const w = await open(role);
      await w.log(offer(["ac-kilo"]));
      for (const [x, y] of [[6, 6], [1, 1], [5, 5]] as const) await clickCell(w, x, y);
      expect(w.sent().filter((c) => "replyToQuestion" in c)).toEqual([]);
    }
  });

  test("an offered actor with no token has a button that replies", async () => {
    const w = await open("dm");
    await w.log(offer(["ac-papa", "ac-kilo"]));
    expect(marks(w)).toEqual(["tk-ac-kilo"]);
    await press(w, "reply", "Papa");
    expect(w.sent()).toEqual([replied({ targetId: "ac-papa" })]);
  });

  // VTT-1474
  test("a token on a square out of sight has no mark and takes no click", async () => {
    const w = await open("player", { log: world({ visible: ["1,1", "2,1"] }) });
    await w.log(offer(["ac-kilo", "ac-bo"]));
    expect(marks(w)).toEqual(["tk-ac-bo"]);
    await clickCell(w, 1, 3);
    expect(w.sent().filter((c) => "replyToQuestion" in c)).toEqual([]);
    expect(buttons(w, "reply")).toHaveLength(2);
  });

  test("a token on another scene takes no click on this one", async () => {
    const papa = { tokenPlaced: {
      tokenId: "tk-papa", sceneId: "sc-1", actorId: "ac-papa", position: { x: 5, y: 5 },
    } };
    for (const role of ["player", "dm"] as const) {
      const w = await open(role, { log: [...world({ secondScene: true }), papa] });
      await w.log(offer(["ac-kilo", "ac-papa"]));
      expect(marks(w)).toEqual(["tk-ac-kilo"]);
      await clickCell(w, 5, 5);
      expect(w.sent().filter((c) => "replyToQuestion" in c)).toEqual([]);
      await clickCell(w, 1, 3);
      expect(w.sent().at(-1)).toEqual(replied({ targetId: "ac-kilo" }));
    }
  });

  for (const role of ["dm", "agent"] as const) {
    // VTT-1473
    test(`${role}: armed doors take the board back`, async () => {
      const w = await open(role, { log: world({ door: true }) });
      const arm = async (): Promise<void> => {
        w.root.querySelector<HTMLElement>('[data-action="arm-doors"]')!.click();
        await settle();
      };
      await w.log(offer(["ac-kilo", "ac-bo"]));
      await arm();
      expect(marks(w)).toEqual([]);
      await clickCell(w, 2, 1);
      expect(w.sent()).toEqual([]);
      await clickCell(w, 1, 3);
      expect(w.sent()).toEqual([{ openDoor: { sceneId: "sc-2", at: { x: 1, y: 3 } } }]);
      await arm();
      expect(marks(w)).toEqual(["tk-ac-bo", "tk-ac-kilo"]);
      await arm();
      await press(w, "reply", "Bo");
      expect(w.sent().at(-1)).toEqual(replied({ targetId: "ac-bo" }));
    });
  }

  test("the button under the pointer lights its token, and back", async () => {
    const w = await open("player");
    await w.log(offer(["ac-kilo", "ac-bo"]));
    const over = (el: Element, how: "enter" | "leave"): void => {
      const also = how === "enter" ? "over" : "out";
      for (const t of [`pointer${how}`, `mouse${how}`, `pointer${also}`, `mouse${also}`]) {
        el.dispatchEvent(new MouseEvent(t, { bubbles: true }));
      }
    };
    const lit = (): number =>
      w.root.querySelectorAll(".token.aim, .question button.aim").length;
    const button = buttons(w, "reply").find((b) => b.dataset.targetToken === "tk-ac-bo")!;
    const token = w.root.querySelector('[data-token-id="tk-ac-bo"]')!;
    over(button, "enter");
    expect(token.classList.contains("aim")).toBe(true);
    over(button, "leave");
    expect(lit()).toBe(0);
    over(token, "enter");
    expect(button.classList.contains("aim")).toBe(true);
  });

  // VTT-1473 VTT-1474
  test("an armed ability gives the board to the question", async () => {
    const w = await open("player");
    Array.from(w.root.querySelectorAll<HTMLElement>(".player button"))
      .find((b) => b.textContent === "Shove")!.click();
    await settle();
    expect(marks(w)).toContain("tk-ac-oscar");
    await w.log(offer(["ac-kilo", "ac-ada"]));
    expect(marks(w)).toEqual(["tk-ac-ada", "tk-ac-kilo"]);
    await clickCell(w, 1, 3);
    expect(w.sent().at(-1)).toEqual(replied({ targetId: "ac-kilo" }));
  });
});

describe("a target of the character's own team", () => {
  const ways: [string, (w: Win, id: string, x: number, y: number) => Promise<void>][] = [
    ["button", async (w, id) => {
      buttons(w, "reply").find((b) => b.dataset.targetToken === `tk-${id}`)!.click();
      await settle();
    }],
    ["click", (w, _, x, y) => clickCell(w, x, y)],
  ];
  const ids = ["ac-ada", "ac-bo", "ac-cy", "ac-kilo"];
  const more = { aimsAtEnemy: true };
  for (const [way, aim] of ways) {
    // VTT-1459 VTT-1475
    test(`by ${way}: asked once, no sends nothing, yes sends`, async () => {
      // The use is another team's: the asked character's team decides.
      const w = await open("player");
      await w.log(offer(ids, { more, by: "ac-kilo" }));
      w.answer.yes = false;
      await aim(w, "ac-cy", 3, 1);
      expect(w.asked).toHaveLength(1);
      expect(w.asked[0]).toContain("Cy");
      expect(w.asked[0]).not.toMatch(/\b(ac|tk|ab|us)-/);
      expect(w.sent()).toEqual([]);
      expect(targets(w)).toHaveLength(4);
      w.answer.yes = true;
      await aim(w, "ac-cy", 3, 1);
      expect(w.asked).toHaveLength(2);
      expect(w.sent()).toEqual([replied({ targetId: "ac-cy" })]);
    });

    // VTT-1475
    test(`by ${way}: nothing is asked when it need not be`, async () => {
      const silent: [Role, string, number, number, Json][] = [
        ["player", "ac-ada", 1, 1, more], ["player", "ac-kilo", 1, 3, more],
        ["player", "ac-bo", 2, 1, {}],
        ["dm", "ac-bo", 2, 1, more], ["agent", "ac-bo", 2, 1, more],
      ];
      for (const [role, id, x, y, m] of silent) {
        const w = await open(role);
        w.answer.yes = false;
        await w.log(offer(ids, { more: m }));
        await aim(w, id, x, y);
        expect(w.asked).toEqual([]);
        expect(w.sent()).toEqual([replied({ targetId: id })]);
      }
    });
  }
});

describe("breaking off", () => {
  for (const role of ["dm", "agent"] as const) {
    // VTT-1450 VTT-1478
    test(`the ${role} is asked first, and every kind may be broken off`, async () => {
      for (const kind of KINDS) {
        const w = await open(role);
        await w.log(ask(kind));
        w.answer.yes = false;
        await press(w, "break-off-use");
        expect(w.asked).toHaveLength(1);
        expect(w.sent()).toEqual([]);
        expect(form(w)).not.toBeNull();
        w.answer.yes = true;
        await press(w, "break-off-use");
        expect(w.asked).toHaveLength(2);
        expect(w.sent()).toEqual([{ breakOffUse: { useId: "us-1" } }]);
      }
    });
  }

  // VTT-1450 VTT-1478
  test("no player and no spectator is shown a way to", async () => {
    for (const [role, watching] of [
      ["player", "ac-ada"], ["player", "ac-bo"], ["spectator", "ac-ada"],
    ] as const) {
      const w = await open(role, { watching });
      await w.log(ask("one"));
      expect(w.root.querySelector('[data-action="break-off-use"]')).toBeNull();
      expect(w.root.textContent).not.toMatch(/break off/i);
    }
  });
});

const IDS = /(?<![a-z])(ac|tk|lb|ab|us|tm|sc)-[a-z0-9]/;

/** The words a window shows; a console's other lists name things by id. */
function shown(w: Win): string {
  const within = w.root.querySelector(".dm") ? ".question, .feed, .ticker" : ".question, *";
  const parts: string[] = [];
  for (const el of Array.from(w.root.querySelectorAll(within))) {
    parts.push(el.textContent ?? "");
    for (const a of ["title", "aria-label", "placeholder", "alt"]) {
      parts.push(el.getAttribute(a) ?? "");
    }
  }
  return parts.filter(Boolean).join("\n");
}

const GIVEN: [Kind, Json, string[]][] = [
  ["one", { name: "way", option: "lb-left", chosenNames: ["To the left"] }, ["To the left"]],
  ["several", { options: ["lb-red", "lb-blue"], chosenNames: ["Red", "Blue"] }, ["Red", "Blue"]],
  ["number", { name: "many", number: 4 }, ["4"]],
  ["target", { name: "whom", targetId: "ac-bo" }, ["Bo"]],
  ["text", { name: "say", text: "Juliett speaks" }, ["Juliett speaks"]],
  ["ruling", { name: "rule", option: "lb-yes", chosenNames: ["It holds"] }, ["It holds"]],
];

describe("names and the Story", () => {
  for (const role of ["dm", "agent", "player", "spectator"] as const) {
    // VTT-1458
    test(`${role}: what was asked, given and broken off is told in names`, async () => {
      const w = await open(role);
      for (const [n, [kind, given, words]] of GIVEN.entries()) {
        const ordinal = n + 1;
        const was = feed(w);
        await w.log(ask(kind, { ordinal }));
        const asked = feed(w).slice(was.length);
        expect(asked).toContain(WORDING);
        expect(asked).toContain("Shove");
        expect(asked).toContain("Ada");
        expect(shown(w)).not.toMatch(IDS);
        const then = feed(w);
        await w.log({ useReplied: { useId: "us-1", given: { ordinal, ...given } } });
        const told = feed(w).slice(then.length);
        for (const word of words) expect(told).toContain(word);
        expect(shown(w)).not.toMatch(IDS);
      }
      await w.log(ask("one", { ordinal: 9 }));
      const was = feed(w);
      await w.log(end("us-1"));
      expect(feed(w).length).toBeGreaterThan(was.length);
      expect(feed(w).slice(was.length)).toMatch(/br[eo]ak|broke/i);
      expect(shown(w)).not.toMatch(IDS);
    });
  }

  // VTT-1459
  test("a player is shown no id of an ability or actor the window cannot name", async () => {
    const w = await open("player");
    const a = ask("target", { by: "ac-zulu", more: { targetIds: ["ac-yankee", "ac-kilo"] } });
    ((a.useAsked as Json).soFar as Json).abilityId = "ab-unknown";
    await w.log(a);
    expect(buttons(w, "reply")).toHaveLength(2);
    expect(shown(w)).not.toMatch(IDS);
    await w.log({ useReplied: { useId: "us-1", given: { ordinal: 1, targetId: "ac-yankee" } } });
    expect(shown(w)).not.toMatch(IDS);
  });

  test("markup in a wording and a name is shown as text", async () => {
    const w = await open("player");
    await w.log(ask("one", { more: {
      wording: "<img src=x> now?", options: [{ label: "lb-x", name: "<i>Xray</i>" }],
    } }));
    expect(form(w)!.querySelector("img, i")).toBeNull();
    expect(buttons(w, "reply")[0]!.textContent).toBe("<i>Xray</i>");
  });
});

describe("nothing else says that a reply is awaited", () => {
  /** The window less the Story, the events panel and the form. */
  function rest(w: Win): string {
    const copy = w.root.cloneNode(true) as HTMLElement;
    for (const el of Array.from(copy.querySelectorAll(".feed, .ticker, .question"))) {
      el.remove();
    }
    return copy.innerHTML;
  }
  for (const [role, watching] of [
    ["player", "ac-ada"], ["player", "ac-bo"], ["spectator", "ac-ada"],
    ["dm", ""], ["agent", ""],
  ] as const) {
    // VTT-1459
    test(`${role} ${watching}: the rest of the window is as before`, async () => {
      for (const kind of KINDS.filter((k) => k !== "target")) {
        const w = await open(role, watching ? { watching } : {});
        const was = rest(w);
        const entries = w.root.querySelector(".feed")!.children.length;
        await w.log(ask(kind));
        expect(w.root.querySelector(".feed")!.children.length).toBe(entries + 1);
        expect(rest(w)).toBe(was);
        expect(toast(w)).toBe("");
      }
    });
  }
});
