import "./support/dom";
import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { boot } from "../src/app";
import { NOVEMBER, abilityRefs } from "./support/held";

// Independent QA of a question of an item, and of where an item's tally shows,
// over the whole window: boot() with a fake socket and fake HTTP answers.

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
const POUR = {
  id: "ab-pour", name: "Pour", range: 9, maxTargets: 1,
  usage: { kind: "tally", cost: 2 }, item: { place: "mike", form: "zulu" },
};
const entry = (id: string, name: string, form: string): Json => ({
  id, name, form, description: "", values: {}, categories: {}, perValue: {},
});
const place = (key: string, name: string): Json => ({
  key, name, description: "", forms: ["zulu", "xray"], abilities: false,
  copies: true, states: [], othersMayChoose: true,
});
const RULESET: Json = {
  id: "r", name: "R", abilities: [SHOVE, POUR], conditions: [], resources: [],
  properties: [], sheet: [], charts: [],
  forms: [
    {
      key: "zulu", name: "Zulu", description: "", properties: [],
      tally: { name: "Drops", description: "What is left." },
    },
    { key: "xray", name: "Xray", description: "", properties: [] },
  ],
  catalogue: [entry("echo", "Echo Flask", "zulu"), entry("golf", "Golf Rope", "xray")],
  places: [place("mike", "Mike Rack"), place("kilo", "Kilo Hook"), NOVEMBER],
};

const CREW: [string, string, string][] = [
  ["ac-ada", "Ada", "p-1"], ["ac-bo", "Bo", "p-1"], ["ac-cy", "Cy", "p-2"],
];
const SHEETS: Record<string, Json> = {
  "ac-ada": {
    r1: { entryId: "echo", place: "mike", tally: 2 },
    r2: { entryId: "echo", place: "kilo", state: "lit", tally: 0 },
    r3: { entryId: "golf", place: "mike" },
  },
  "ac-bo": { r1: { entryId: "echo", place: "mike", tally: 7 } },
  "ac-cy": {},
};

/** The log every window folds: a hall with the crew, whose sheets hold items. */
function world(): Json[] {
  const log: Json[] = [
    { sessionStarted: { name: "Evening" } },
    { sceneCreated: { sceneId: "sc-1", name: "Hall", gridWidth: 8, gridHeight: 8 } },
  ];
  CREW.forEach(([actorId, name, who], x) => log.push(
    { actorAdded: { actor: {
      actorId, name, kind: "ACTOR_KIND_PARTY_MEMBER",
      references: { ...SHEETS[actorId], ...abilityRefs(SHOVE.id, POUR.id) },
    } } },
    { actorControlGranted: {
      actorId, participantId: who, kind: "ACTOR_KIND_PARTY_MEMBER",
    } },
    { tokenPlaced: {
      tokenId: `tk-${actorId}`, sceneId: "sc-1", actorId, position: { x, y: 1 },
    } },
  ));
  return log;
}

const WORDING = "Which of them, Tango?";

interface AskOpts {
  ordinal?: number;
  asked?: string;
  sheet?: string;
  items?: Json[];
}

/** Ada's own three items, the first two of one name. */
const OWN: Json[] = [
  { referenceId: "r1", entryId: "echo", name: "Echo Flask", place: "mike" },
  { referenceId: "r2", entryId: "echo", name: "Echo Flask", place: "kilo" },
  { referenceId: "r3", entryId: "golf", name: "Golf Rope", place: "mike" },
];

function ask(o: AskOpts = {}): Json {
  return { useAsked: {
    useId: "us-1",
    soFar: { actorId: "ac-ada", abilityId: SHOVE.id, targetIds: ["ac-bo"], useId: "us-1" },
    question: {
      ordinal: o.ordinal ?? 3, name: "which", kind: "KIND_ITEM", wording: WORDING,
      ...(o.asked === "" ? {} : { askedActorId: o.asked ?? "ac-ada" }),
      sheetActorId: o.sheet ?? "ac-ada", items: o.items ?? OWN,
    },
  } };
}

/** The same question as a log holds it whose character was not asked. */
const askedElsewhere: Json = { useAsked: {
  useId: "us-1",
  soFar: { actorId: "ac-ada", abilityId: SHOVE.id, targetIds: ["ac-bo"], useId: "us-1" },
  question: {
    ordinal: 3, name: "which", kind: "KIND_ITEM", wording: WORDING, askedActorId: "ac-ada",
  },
} };

// ---- the window ---------------------------------------------------------

interface Win {
  root: HTMLElement;
  log(...payloads: Json[]): Promise<void>;
  watch(actorId: string, log: Json[]): Promise<void>;
  sent(): Json[];
  result(r: Json): Promise<void>;
  /** Drop the connection, press Reconnect and open the new one. */
  redial(): Promise<void>;
}

async function open(role: Role, watching = "ac-ada", ruleset = RULESET): Promise<Win> {
  const routes: Json = {
    "/api/me": { participantId: role === "player" ? "p-1" : "p-x", name: "Me", role },
    "/api/ruleset": ruleset,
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
    root,
    log: async (...ps) => {
      ps.forEach(event);
      await settle();
    },
    watch: async (actorId, log) => {
      give({ viewpointChanged: { actorId } });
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
  give({ catchUpHead: { headSequence: String(world().length) } });
  give({ presenceSnapshot: {} });
  if (role === "player" || role === "spectator") {
    give({ watchableChanged: {
      actors: CREW.filter((c) => role === "spectator" || c[2] === "p-1")
        .map(([actorId, name]) => ({ actorId, name, abilityIds: [SHOVE.id, POUR.id] })),
      ...(role === "spectator" ? { controlsNoPartyMember: true } : {}),
    } });
    give({ viewpointChanged: { actorId: watching } });
  }
  await w.log(...world());
  return w;
}

const forms = (w: Win): number => w.root.querySelectorAll(".question").length;
const buttons = (w: Win): HTMLButtonElement[] =>
  Array.from(w.root.querySelectorAll<HTMLButtonElement>('.question [data-action="reply"]'));
const labels = (w: Win): string[] => buttons(w).map((b) => b.textContent ?? "");
async function press(w: Win, at: number): Promise<void> {
  buttons(w)[at]!.click();
  await settle();
}
const text = (w: Win, selector: string): string =>
  w.root.querySelector(selector)?.textContent ?? "";
const reply = (referenceId: string, ordinal = 3): Json => ({
  replyToQuestion: { useId: "us-1", given: { ordinal, referenceId } },
});

const OWN_LABELS = [
  "Echo Flask (Mike Rack, Drops 2)", "Echo Flask (Kilo Hook, Drops 0)", "Golf Rope (Mike Rack)",
];

describe("who is shown the items, and what a press sends", () => {
  for (const role of ["player", "dm", "agent"] as const) {
    // VTT-1509
    test(`${role}: one button per item, and a press replies with its reference`, async () => {
      for (const [at, id] of ["r1", "r2", "r3"].entries()) {
        const w = await open(role);
        expect(forms(w)).toBe(0);
        await w.log(ask());
        expect(forms(w)).toBe(1);
        expect(text(w, ".question")).toContain(WORDING);
        expect(labels(w)).toEqual(OWN_LABELS);
        await press(w, at);
        expect(w.sent()).toEqual([reply(id)]);
      }
    });

    test(`${role}: a second press sends nothing, on any button`, async () => {
      const w = await open(role);
      await w.log(ask());
      const before = buttons(w);
      await press(w, 1);
      for (const b of [...before, ...buttons(w)]) b.click();
      await w.log({ narrationAdded: { text: "A bell rings." } });
      for (const b of buttons(w)) b.click();
      await settle();
      expect(w.sent()).toEqual([reply("r2")]);
    });

    test(`${role}: after a refusal another item may be pressed`, async () => {
      const w = await open(role);
      await w.log(ask());
      await press(w, 1);
      await w.result({ ok: false, error: "That one is not there." });
      expect(text(w, ".toast")).toBe("That one is not there.");
      expect(labels(w)).toEqual(OWN_LABELS);
      await press(w, 0);
      await press(w, 2);
      expect(w.sent()).toEqual([reply("r2"), reply("r1")]);
    });

    test(`${role}: after a lost connection it may be pressed again`, async () => {
      const w = await open(role);
      await w.log(ask());
      await press(w, 2);
      await w.redial();
      await press(w, 2);
      await press(w, 2);
      expect(w.sent()).toEqual([reply("r3"), reply("r3")]);
    });

    test(`${role}: an ok frees no second press`, async () => {
      const w = await open(role);
      await w.log(ask());
      await press(w, 0);
      await w.result({ ok: true });
      for (const b of buttons(w)) b.click();
      await settle();
      expect(w.sent()).toEqual([reply("r1")]);
    });

    test(`${role}: the form goes with the reply, and the next has its own number`, async () => {
      const w = await open(role);
      await w.log(ask());
      await press(w, 0);
      await w.log({ useReplied: {
        useId: "us-1", given: { ordinal: 3, referenceId: "r1", chosenNames: ["Echo Flask"] },
      } });
      expect(forms(w)).toBe(0);
      await w.log(ask({ ordinal: 4, items: OWN.slice(1) }));
      expect(labels(w)).toEqual(OWN_LABELS.slice(1));
      await press(w, 0);
      expect(w.sent()).toEqual([reply("r1"), reply("r2", 4)]);
    });
  }

  test("a player watching another character, and a spectator, have no form", async () => {
    for (const [role, watching] of [["player", "ac-bo"], ["spectator", "ac-ada"]] as const) {
      const w = await open(role, watching);
      await w.log(askedElsewhere);
      expect(text(w, ".feed")).toContain(WORDING);
      expect([forms(w), buttons(w).length]).toEqual([0, 0]);
      // Not even where the items should have come along.
      await w.log({ useBrokenOff: { useId: "us-1" } }, ask({ ordinal: 4 }));
      expect([forms(w), buttons(w).length]).toEqual([0, 0]);
    }
  });

  test("the form follows a player to the character asked", async () => {
    const w = await open("player", "ac-bo");
    await w.log(askedElsewhere);
    await w.watch("ac-ada", [...world(), ask()]);
    expect(labels(w)).toEqual(OWN_LABELS);
    await w.watch("ac-bo", [...world(), askedElsewhere]);
    expect(forms(w)).toBe(0);
  });

  test("a question to the DM is the DM's and the agent's, without the tally", async () => {
    for (const role of ["dm", "agent", "player", "spectator"] as const) {
      const w = await open(role);
      await w.log(ask({ asked: "" }));
      expect(labels(w)).toEqual(role === "dm" || role === "agent"
        ? ["Echo Flask (Mike Rack)", "Echo Flask (Kilo Hook)", "Golf Rope (Mike Rack)"] : []);
    }
  });
});

describe("what a button of an item reads", () => {
  // VTT-1509
  test("another character's items show no tally, though the window holds it", async () => {
    for (const role of ["player", "dm", "agent"] as const) {
      const w = await open(role);
      await w.log(ask({ sheet: "ac-bo", items: OWN.slice(0, 1) }));
      expect(labels(w)).toEqual(["Echo Flask (Mike Rack)"]);
      await press(w, 0);
      expect(w.sent()).toEqual([reply("r1")]);
    }
  });

  // VTT-1509
  test("the tally is the one of the sheet asked about, as it stands now", async () => {
    const w = await open("dm");
    await w.log(ask({ asked: "ac-bo", sheet: "ac-bo", items: OWN.slice(0, 1) }));
    expect(labels(w)).toEqual(["Echo Flask (Mike Rack, Drops 7)"]);
  });

  test("the name is the one given, and a place not known is its key", async () => {
    const w = await open("player");
    await w.log(ask({ sheet: "ac-bo", items: [
      { referenceId: "x1", entryId: "echo", name: "Papa Jug", place: "oscar" },
      { referenceId: "x2", entryId: "unheard", name: "Quebec <b> & Co", place: "kilo" },
    ] }));
    expect(labels(w)).toEqual(["Papa Jug (oscar)", "Quebec <b> & Co (Kilo Hook)"]);
    await press(w, 1);
    expect(w.sent()).toEqual([reply("x2")]);
  });

  // VTT-1509
  test("with no form known the tally is called tally", async () => {
    const w = await open("player", "ac-ada", { ...RULESET, forms: [] });
    await w.log(ask());
    expect(labels(w)).toEqual([
      "Echo Flask (Mike Rack, tally 2)", "Echo Flask (Kilo Hook, tally 0)", "Golf Rope (Mike Rack)",
    ]);
  });
});

describe("the forms of the ruleset's answer reach the window", () => {
  // VTT-1509
  test("a player's sheet and buttons, as the log changes the tally", async () => {
    const w = await open("player");
    const pour = (): string[] => Array.from(
      w.root.querySelectorAll<HTMLButtonElement>(".sheet button"), (b) => `${b.title}:${b.disabled}`,
    ).filter((t) => t.includes("costs"));
    expect(text(w, ".sheet")).toContain("Echo Flask (Drops 2)");
    expect(text(w, ".sheet")).toContain("Echo Flask (lit, Drops 0)");
    expect(pour()).toEqual(["Drops 2, costs 2:false"]);
    await w.log({ referenceChanged: {
      actorId: "ac-ada", referenceId: "r1", place: "mike", tally: 1,
    } });
    expect(text(w, ".sheet")).toContain("Echo Flask (Drops 1)");
    expect(pour()).toEqual(["Drops 1, costs 2 — not enough:true"]);
  });

  for (const role of ["dm", "agent"] as const) {
    // VTT-1509
    test(`the ${role}'s console and Events panel`, async () => {
      const w = await open(role);
      const row = (): HTMLElement => w.root.querySelector<HTMLElement>(
        '.reference-actor[data-actor="ac-ada"] [data-reference="r1"]',
      )!;
      const box = (): HTMLInputElement => row().querySelector<HTMLInputElement>(".reference-tally")!;
      expect(row().querySelector(".reference-label")!.textContent)
        .toBe("r1: Echo Flask in Mike Rack, Drops 2");
      box().focus();
      box().value = "-4";
      box().dispatchEvent(new Event("input", { bubbles: true }));
      await w.log({ referenceChanged: {
        actorId: "ac-ada", referenceId: "r1", place: "kilo", state: "lit", tally: 1,
      } });
      expect(text(w, ".ticker")).toContain("in Kilo Hook (lit), Drops 1");
      expect([box().value, document.activeElement === box()]).toEqual(["-4", true]);
      const change = (): void =>
        row().querySelector<HTMLButtonElement>('[data-action="change-reference"]')!.click();
      change();
      await settle();
      expect(w.sent()).toEqual([]);
      expect(text(w, ".toast"))
        .toBe("Give Drops a value that is a whole number from 0 to 2147483647.");
      expect(box().value).toBe("-4");
      box().value = "0";
      box().dispatchEvent(new Event("input", { bubbles: true }));
      change();
      await settle();
      expect(w.sent()).toEqual([{ changeReference: {
        actorId: "ac-ada", referenceId: "r1", place: "kilo", state: "lit", tally: 0,
      } }]);
      await w.result({ ok: true });
      expect(box().value).toBe("1");
    });
  }

  // VTT-1509
  test("a player's and a spectator's window have no console and no Events panel", async () => {
    for (const role of ["player", "spectator"] as const) {
      const w = await open(role);
      expect(w.root.querySelectorAll(".dm, .ticker, input.reference-tally").length).toBe(0);
    }
  });
});
