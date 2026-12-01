import "./support/dom";
import { afterEach, beforeEach, expect, test } from "bun:test";
import { boot } from "../src/app";
import type { Session } from "../src/session";
import { record } from "./support/ceiling";

type Frame = Record<string, unknown>;

function setURL(url: string): void {
  (globalThis as unknown as { happyDOM: { setURL(u: string): void } })
    .happyDOM.setURL(url);
}

class FakeSocket {
  static readonly OPEN = 1;
  static instances: FakeSocket[] = [];
  readyState = 0;
  readonly sent: string[] = [];
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onclose: ((ev: { code: number; reason: string }) => void) | null = null;
  onmessage: ((ev: { data: string }) => void) | null = null;
  constructor(readonly url: string) {
    FakeSocket.instances.push(this);
  }
  open(): void {
    this.readyState = FakeSocket.OPEN;
    this.onopen?.();
  }
  deliver(frame: Frame): void {
    this.onmessage?.({ data: JSON.stringify(frame) });
  }
  send(data: string): void {
    this.sent.push(data);
  }
  close(): void {
    this.readyState = 3;
    this.onclose?.({ code: 1000, reason: "" });
  }
}

interface Read {
  actor: string | null;
  query: string;
  auth: string | null;
  answer: (actor: string, total: number) => void;
  body: (body: unknown) => void;
  fail: (status: number) => void;
  reject: () => void;
}

const nativeFetch = globalThis.fetch;
const nativeWS = globalThis.WebSocket;
let open: Session[] = [];

const RULESET = {
  id: "r", name: "R", abilities: [], conditions: [], resources: ["hp"],
  properties: [
    { key: "hp", type: "resource", name: "Health", description: "life" },
    {
      key: "ac", type: "derived", name: "Armour", description: "how hard to hit",
      parts: [
        { name: "Base", expression: "10" }, { name: "Bonus", expression: "1" },
      ],
    },
  ],
  sheet: [{
    name: "P",
    sections: [{ name: "Stats", kind: "values", values: ["hp", "ac"] }],
  }],
  places: [
    { key: "pack", name: "Pack", description: "", forms: [], abilities: false,
      copies: true, states: [] },
    { key: "belt", name: "Belt", description: "", forms: [], abilities: false,
      copies: true, states: [] },
  ],
  catalogue: [],
};

const valueOf = (total: number): unknown => ({
  key: "ac", total,
  parts: [{ name: "Base", value: total - 1 }, { name: "Bonus", value: 1 }],
});

function authOf(init: RequestInit | undefined): string | null {
  return new Headers(init?.headers).get("Authorization");
}

/** Serve the routes; every /api/derived read waits for the test. */
function serve(role: string, participantId: string): Read[] {
  const reads: Read[] = [];
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input instanceof Request ? input.url : input));
    const path = url.pathname;
    if (path === "/api/me") {
      return Response.json({ participantId, name: "Me", role });
    }
    if (path === "/api/ruleset") return Response.json(RULESET);
    if (path === "/api/adventures") return Response.json({ adventures: [] });
    if (path !== "/api/derived") return new Response("", { status: 404 });
    return new Promise<Response>((resolve, reject) => {
      const body = (b: unknown) => resolve(Response.json(b));
      record(reads, {
        actor: url.searchParams.get("actor"),
        query: url.search,
        auth: authOf(init),
        answer: (actor, total) => body({ actor, derived: [valueOf(total)] }),
        body,
        fail: (status) => resolve(new Response("", { status })),
        reject: () => reject(new TypeError("network down")),
      });
    });
  }) as typeof fetch;
  return reads;
}

async function settle(): Promise<void> {
  for (let round = 0; round < 3; round++) {
    for (let i = 0; i < 8; i++) await Promise.resolve();
    await new Promise((r) => setTimeout(r, 0));
  }
}

let seq = 0;
function entry(payload: Frame): Frame {
  seq++;
  return {
    event: {
      eventId: `e-${seq}`, sequence: String(seq), sessionId: "sess-1",
      actorRole: "dm", participantId: "p-dm", ...payload,
    },
  };
}

const sheetOf = (actorId: string, name: string, current: number): Frame => ({
  actorAdded: {
    actor: {
      actorId, name, resources: { hp: { current, max: 9 } },
      references: { r1: { entryId: "sword", place: "pack", state: "" } },
    },
  },
});

function seed(sock: FakeSocket): void {
  seq = 0;
  sock.deliver(entry({ sessionStarted: { name: "Night" } }));
  sock.deliver(entry({
    sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 8, gridHeight: 8 },
  }));
  sock.deliver(entry(sheetOf("a1", "Lera", 4)));
  sock.deliver(entry({
    actorControlGranted: {
      actorId: "a1", participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER",
    },
  }));
  sock.deliver(entry(sheetOf("a2", "Bram", 6)));
  sock.deliver(entry({
    actorControlGranted: {
      actorId: "a2", participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER",
    },
  }));
  sock.deliver(entry({
    tokenPlaced: {
      tokenId: "t1", sceneId: "s1", actorId: "a1", position: { x: 1, y: 1 },
    },
  }));
}

function watching(
  sock: FakeSocket, viewpoint: string, ids: [string, string][],
): void {
  sock.deliver({
    watchableChanged: { actors: ids.map(([actorId, name]) => ({ actorId, name })) },
  });
  sock.deliver({ viewpointChanged: viewpoint === "" ? {} : { actorId: viewpoint } });
}

interface Table {
  r: HTMLElement;
  s: Session | null;
  sock: FakeSocket;
  reads: Read[];
}

async function table(role: string): Promise<Table> {
  localStorage.setItem("vtt.token", "tok");
  const reads = serve(role, "p");
  FakeSocket.instances = [];
  globalThis.WebSocket = FakeSocket as unknown as typeof WebSocket;
  const r = document.createElement("div");
  r.id = "app";
  document.body.replaceChildren(r);
  const s = boot(r);
  if (s) open.push(s);
  const sock = FakeSocket.instances[0];
  if (!sock) throw new Error("the app opened no socket");
  sock.open();
  if (role === "player" || role === "spectator") {
    watching(sock, "a1", [["a1", "Lera"]]);
  }
  seed(sock);
  await settle();
  return { r, s, sock, reads };
}

const hp = (actorId: string, delta: number, newValue: number): Frame =>
  entry({ resourceChanged: { actorId, resource: "hp", delta, newValue } });
const added = (referenceId: string, place = "pack"): Frame => entry({
  referenceAdded: {
    actorId: "a1", referenceId, reference: { entryId: "shield", place, state: "" },
  },
});
const moved = (referenceId: string, place: string, state = ""): Frame =>
  entry({ referenceChanged: { actorId: "a1", referenceId, place, state } });
const removed = (referenceId: string): Frame =>
  entry({ referenceRemoved: { actorId: "a1", referenceId } });

const panel = (r: HTMLElement): string =>
  r.querySelector(".player")?.textContent ?? "";
const heading = (r: HTMLElement): string =>
  r.querySelector(".player h2")?.textContent ?? "";
const hasRow = (r: HTMLElement): boolean => panel(r).includes("Armour");
const chip = (r: HTMLElement, name: string): HTMLButtonElement | undefined =>
  Array.from(r.querySelectorAll<HTMLButtonElement>(".player button"))
    .find((b) => b.textContent === name);

function stored(store: Storage): string {
  const all: Record<string, string | null> = {};
  for (let i = 0; i < store.length; i++) {
    const k = store.key(i);
    if (k !== null) all[k] = store.getItem(k);
  }
  return JSON.stringify(all);
}

const plain = (v: unknown): string =>
  JSON.stringify(v, (_k, x: unknown) => (typeof x === "bigint" ? String(x) : x));

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  setURL("http://localhost/");
  open = [];
});

afterEach(() => {
  for (const s of open) s.close();
  globalThis.fetch = nativeFetch;
  globalThis.WebSocket = nativeWS;
  document.body.innerHTML = "";
});

// VTT-1196
test("qaDV: at boot the panel reads once, for its actor, by token", async () => {
  const { r, reads } = await table("player");
  expect(reads).toHaveLength(1);
  expect(reads[0]!.actor).toBe("a1");
  expect(reads[0]!.query).toBe("?actor=a1");
  expect(reads[0]!.auth).toBe("Bearer tok");
  expect(hasRow(r)).toBe(false);
  reads[0]!.answer("a1", 111);
  await settle();
  expect(panel(r)).toContain("Armour");
  expect(panel(r)).toContain("111");
  expect(panel(r)).toContain("110");
  expect(reads).toHaveLength(1);
});

// VTT-1196
test("qaDV: each change of the drawn actor's sheet reads once more", async () => {
  const { r, sock, reads } = await table("player");
  reads[0]!.answer("a1", 111);
  await settle();
  const steps: [string, () => Frame][] = [
    ["a reference added", () => added("r2")],
    ["a reference moved to another place", () => moved("r2", "belt")],
    ["a reference removed", () => removed("r2")],
    ["a resource changed", () => hp("a1", -1, 3)],
  ];
  let n = 1;
  for (const [what, frame] of steps) {
    sock.deliver(frame());
    await settle();
    n++;
    expect([what, reads.length]).toEqual([what, n]);
    const read = reads[n - 1]!;
    expect([read.actor, read.auth]).toEqual(["a1", "Bearer tok"]);
    read.answer("a1", 100 * n + 11);
    await settle();
    expect(panel(r)).toContain(String(100 * n + 11));
    expect(reads).toHaveLength(n);
  }
});

// A reference whose state alone changes is a change of the sheet's references.
test("qaDV: a reference's state changing reads once more", async () => {
  const { r, sock, reads } = await table("player");
  reads[0]!.answer("a1", 111);
  await settle();
  sock.deliver(moved("r1", "pack", "worn"));
  await settle();
  expect(reads).toHaveLength(2);
  reads[1]!.answer("a1", 222);
  await settle();
  expect(panel(r)).toContain("222");
});

// VTT-1196
test("qaDV: an event not of the drawn actor's sheet reads nothing", async () => {
  const { r, sock, reads } = await table("player");
  reads[0]!.answer("a1", 111);
  await settle();
  const others: [string, Frame][] = [
    ["another actor's resource", hp("a2", -2, 4)],
    ["a narration", entry({ narrationAdded: { text: "Rain falls.", as: "" } })],
    ["a condition", entry({
      conditionApplied: { actorId: "a1", conditionId: "wet" },
    })],
    ["a move", entry({
      tokenMoved: {
        tokenId: "t1", sceneId: "s1", from: { x: 1, y: 1 }, to: { x: 2, y: 1 },
      },
    })],
  ];
  for (const [what, frame] of others) {
    sock.deliver(frame);
    await settle();
    expect([what, reads.length]).toEqual([what, 1]);
    expect([what, panel(r).includes("111")]).toEqual([what, true]);
  }
  sock.deliver(hp("a1", -1, 3));
  await settle();
  expect(reads).toHaveLength(2);
});

// VTT-1196
test("qaDV: an event that leaves the sheet as it was reads nothing", async () => {
  const { r, sock, reads } = await table("player");
  reads[0]!.answer("a1", 111);
  await settle();
  sock.deliver(hp("a1", 0, 4));
  await settle();
  expect(["a resource at its value", reads.length])
    .toEqual(["a resource at its value", 1]);
  sock.deliver(moved("r1", "pack", ""));
  await settle();
  expect(["a reference where it was", reads.length])
    .toEqual(["a reference where it was", 1]);
  expect(panel(r)).toContain("111");
  sock.deliver(moved("r1", "belt", ""));
  await settle();
  expect(reads).toHaveLength(2);
});

// One read in flight: changes meanwhile fold into one follow-up read.
// VTT-1219
test("qaDV: changes while a read is held issue one read at its answer", async () => {
  const { r, sock, reads } = await table("player");
  expect(reads).toHaveLength(1);
  sock.deliver(hp("a1", -1, 3));
  sock.deliver(added("r2"));
  await settle();
  sock.deliver(hp("a1", -1, 2));
  sock.deliver(moved("r2", "belt"));
  await settle();
  expect(reads).toHaveLength(1);
  reads[0]!.answer("a1", 111);
  await settle();
  expect(reads).toHaveLength(2);
  expect([reads[1]!.actor, reads[1]!.auth]).toEqual(["a1", "Bearer tok"]);
  expect(hasRow(r)).toBe(false);
  expect(panel(r)).not.toContain("111");
  expect(panel(r)).toContain("2/9");
  reads[1]!.answer("a1", 222);
  await settle();
  expect(panel(r)).toContain("Armour");
  expect(panel(r)).toContain("222");
  expect(panel(r)).not.toContain("111");
  expect(reads).toHaveLength(2);
});

// One read in flight: a held read that fails is followed by one read.
test.each(["status", "network"] as const)(
  "qaDV: sheet changes while a read is held issue one read when it fails: %s",
  async (how) => {
    const { r, sock, reads } = await table("player");
    sock.deliver(hp("a1", -1, 3));
    sock.deliver(added("r2"));
    sock.deliver(removed("r1"));
    await settle();
    expect(reads).toHaveLength(1);
    if (how === "status") reads[0]!.fail(500);
    else reads[0]!.reject();
    await settle();
    expect(reads).toHaveLength(2);
    expect(reads[1]!.actor).toBe("a1");
    expect(hasRow(r)).toBe(false);
    reads[1]!.answer("a1", 222);
    await settle();
    expect(panel(r)).toContain("222");
    expect(reads).toHaveLength(2);
  },
);

// One read in flight: a follow-up read is itself followed when the sheet moves on.
// VTT-1219
test("qaDV: a change during the follow-up read issues one more read", async () => {
  const { r, sock, reads } = await table("player");
  sock.deliver(hp("a1", -1, 3));
  await settle();
  reads[0]!.answer("a1", 111);
  await settle();
  expect(reads).toHaveLength(2);
  sock.deliver(hp("a1", -1, 2));
  await settle();
  expect(reads).toHaveLength(2);
  reads[1]!.answer("a1", 222);
  await settle();
  expect(reads).toHaveLength(3);
  expect(hasRow(r)).toBe(false);
  reads[2]!.answer("a1", 333);
  await settle();
  expect(panel(r)).toContain("333");
  expect(reads).toHaveLength(3);
});

// VTT-1197
test("qaDV: a sheet change removes the drawn row before the answer", async () => {
  const { r, sock, reads } = await table("player");
  reads[0]!.answer("a1", 111);
  await settle();
  expect(hasRow(r)).toBe(true);
  expect(panel(r)).toContain("111");
  sock.deliver(hp("a1", -1, 3));
  expect(hasRow(r)).toBe(false);
  expect(panel(r)).not.toContain("111");
  expect(panel(r)).toContain("3/9");
  await settle();
  expect(hasRow(r)).toBe(false);
  expect(reads).toHaveLength(2);
  reads[1]!.answer("a1", 222);
  await settle();
  expect(hasRow(r)).toBe(true);
  expect(panel(r)).toContain("222");
  expect(panel(r)).not.toContain("111");
});

const REFERENCE_CHANGES = [
  ["a reference added"], ["a reference moved"], ["a reference removed"],
] as const;

// VTT-1197
test.each(REFERENCE_CHANGES)(
  "qaDV: %s removes the drawn row before the new answer",
  async (what) => {
    const { r, sock, reads } = await table("player");
    reads[0]!.answer("a1", 111);
    await settle();
    expect(hasRow(r)).toBe(true);
    if (what === "a reference added") sock.deliver(added("r2"));
    else if (what === "a reference moved") sock.deliver(moved("r1", "belt"));
    else sock.deliver(removed("r1"));
    expect(hasRow(r)).toBe(false);
    await settle();
    expect(hasRow(r)).toBe(false);
    expect(panel(r)).not.toContain("111");
    expect(panel(r)).toContain("Health");
  },
);

// VTT-1197
test.each([["500", 500], ["404", 404], ["network", 0]] as const)(
  "qaDV: a failed read draws no row and is not retried: %s",
  async (_n, status) => {
    const { r, sock, reads } = await table("player");
    if (status === 0) reads[0]!.reject();
    else reads[0]!.fail(status);
    await settle();
    await settle();
    expect(hasRow(r)).toBe(false);
    expect(panel(r)).toContain("Health");
    expect(reads).toHaveLength(1);
    sock.deliver(entry({ narrationAdded: { text: "Rain falls.", as: "" } }));
    sock.deliver(hp("a2", -1, 5));
    await settle();
    expect(reads).toHaveLength(1);
    expect(hasRow(r)).toBe(false);
    sock.deliver(hp("a1", -1, 3));
    await settle();
    expect(reads).toHaveLength(2);
    reads[1]!.answer("a1", 222);
    await settle();
    expect(hasRow(r)).toBe(true);
    expect(panel(r)).toContain("222");
  },
);

// VTT-1197
test("qaDV: a read failing after a drawn answer leaves no row", async () => {
  const { r, sock, reads } = await table("player");
  reads[0]!.answer("a1", 111);
  await settle();
  expect(hasRow(r)).toBe(true);
  sock.deliver(hp("a1", -1, 3));
  await settle();
  reads[1]!.fail(503);
  await settle();
  expect(hasRow(r)).toBe(false);
  expect(panel(r)).not.toContain("111");
  expect(reads).toHaveLength(2);
});

// VTT-1197
test("qaDV: an answer naming another actor draws nothing", async () => {
  const { r, reads } = await table("player");
  reads[0]!.answer("a2", 111);
  await settle();
  expect(hasRow(r)).toBe(false);
  expect(panel(r)).not.toContain("111");
  expect(panel(r)).toContain("Health");
  const control = await table("player");
  control.reads[0]!.answer("a1", 111);
  await settle();
  expect(hasRow(control.r)).toBe(true);
  expect(panel(control.r)).toContain("111");
});

// VTT-1195
test("qaDV: an answer whose value is absent draws no row", async () => {
  const { r, reads } = await table("player");
  const before = r.querySelector(".player .sheet")?.outerHTML ?? "";
  expect(before).toContain("Health");
  const gone = { key: "ac", why: "missing", missing: "dex" };
  reads[0]!.body({ actor: "a1", derived: [gone] });
  await settle();
  expect(r.querySelector(".player .sheet")?.outerHTML).toBe(before);
  const control = await table("player");
  control.reads[0]!.answer("a1", 111);
  await settle();
  expect(control.r.querySelector(".player .sheet")?.outerHTML).not.toBe(before);
  expect(hasRow(control.r)).toBe(true);
});

// VTT-1196
test.each(["dm", "agent"] as const)(
  "qaDV: a %s's panel reads for the actor its chip selects",
  async (role) => {
    const { r, reads } = await table(role);
    const names: Record<string, string> = { Lera: "a1", Bram: "a2" };
    const first = heading(r);
    const firstId = names[first];
    expect(firstId).toBeDefined();
    const second = first === "Lera" ? "Bram" : "Lera";
    expect(reads).toHaveLength(1);
    expect([reads[0]!.actor, reads[0]!.auth]).toEqual([firstId!, "Bearer tok"]);
    reads[0]!.answer(firstId!, 111);
    await settle();
    expect(panel(r)).toContain("111");

    chip(r, second)!.click();
    expect(heading(r)).toBe(second);
    expect(hasRow(r)).toBe(false);
    expect(panel(r)).not.toContain("111");
    await settle();
    expect(heading(r)).toBe(second);
    expect(hasRow(r)).toBe(false);
    expect(reads).toHaveLength(2);
    expect(reads[1]!.actor).toBe(names[second]!);
    reads[1]!.answer(names[second]!, 222);
    await settle();
    expect(panel(r)).toContain("222");
    expect(panel(r)).not.toContain("111");

    chip(r, first)!.click();
    await settle();
    expect(heading(r)).toBe(first);
    expect(panel(r)).not.toContain("222");
    expect(hasRow(r)).toBe(false);
    expect(reads).toHaveLength(3);
    expect(reads[2]!.actor).toBe(firstId!);
    reads[2]!.answer(firstId!, 333);
    await settle();
    expect(panel(r)).toContain("333");
  },
);

// VTT-1197
test.each(["dm", "agent"] as const)(
  "qaDV: a %s's old actor's late answer is not drawn under the new actor",
  async (role) => {
    const { r, reads } = await table(role);
    const names: Record<string, string> = { Lera: "a1", Bram: "a2" };
    const first = heading(r);
    const firstId = names[first]!;
    const second = first === "Lera" ? "Bram" : "Lera";
    expect(reads).toHaveLength(1);
    chip(r, second)!.click();
    await settle();
    expect(heading(r)).toBe(second);
    expect(reads).toHaveLength(1);
    reads[0]!.answer(firstId, 111);
    await settle();
    expect(heading(r)).toBe(second);
    expect(hasRow(r)).toBe(false);
    expect(panel(r)).not.toContain("111");
    expect(reads).toHaveLength(2);
    expect(reads[1]!.actor).toBe(names[second]!);
    reads[1]!.answer(names[second]!, 222);
    await settle();
    expect(hasRow(r)).toBe(true);
    expect(panel(r)).toContain("222");
    expect(reads).toHaveLength(2);
  },
);

// VTT-1197
test("qaDV: a dm's change to an actor not drawn reads nothing", async () => {
  const { r, sock, reads } = await table("dm");
  const names: Record<string, string> = { Lera: "a1", Bram: "a2" };
  const drawn = names[heading(r)]!;
  const other = drawn === "a1" ? "a2" : "a1";
  reads[0]!.answer(drawn, 111);
  await settle();
  sock.deliver(hp(other, -1, other === "a1" ? 3 : 5));
  await settle();
  expect(reads).toHaveLength(1);
  expect(panel(r)).toContain("111");
  sock.deliver(hp(drawn, -1, drawn === "a1" ? 3 : 5));
  await settle();
  expect(reads).toHaveLength(2);
  expect(reads[1]!.actor).toBe(drawn);
});

// VTT-1196
test("qaDV: a player's switch reads the new character, drops the old", async () => {
  const { r, sock, reads } = await table("player");
  sock.deliver({
    watchableChanged: {
      actors: [{ actorId: "a1", name: "Lera" }, { actorId: "a2", name: "Bram" }],
    },
  });
  await settle();
  reads[0]!.answer("a1", 111);
  await settle();
  expect(panel(r)).toContain("111");
  const n = reads.length;
  sock.deliver({ viewpointChanged: { actorId: "a2" } });
  seq = 0;
  sock.deliver(entry(sheetOf("a2", "Bram", 6)));
  sock.deliver(entry({
    actorControlGranted: {
      actorId: "a2", participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER",
    },
  }));
  expect(panel(r)).not.toContain("111");
  await settle();
  expect(heading(r)).toBe("Bram");
  expect(hasRow(r)).toBe(false);
  expect(panel(r)).not.toContain("111");
  expect(reads).toHaveLength(n + 1);
  expect(reads[n]!.actor).toBe("a2");
  reads[n]!.answer("a2", 222);
  await settle();
  expect(panel(r)).toContain("222");
  expect(panel(r)).toContain("6/9");
});

// VTT-1197
test("qaDV: a player's old character's late answer is not drawn", async () => {
  const { r, sock, reads } = await table("player");
  sock.deliver({
    watchableChanged: {
      actors: [{ actorId: "a1", name: "Lera" }, { actorId: "a2", name: "Bram" }],
    },
  });
  await settle();
  expect(reads).toHaveLength(1);
  sock.deliver({ viewpointChanged: { actorId: "a2" } });
  seq = 0;
  sock.deliver(entry(sheetOf("a2", "Bram", 6)));
  sock.deliver(entry({
    actorControlGranted: {
      actorId: "a2", participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER",
    },
  }));
  await settle();
  expect(heading(r)).toBe("Bram");
  expect(reads).toHaveLength(1);
  reads[0]!.answer("a1", 111);
  await settle();
  expect(hasRow(r)).toBe(false);
  expect(panel(r)).not.toContain("111");
  expect(reads).toHaveLength(2);
  expect(reads[1]!.actor).toBe("a2");
  reads[1]!.answer("a2", 222);
  await settle();
  expect(panel(r)).toContain("222");
});

// VTT-1196
test("qaDV: a spectator's window issues no read of /api/derived", async () => {
  const perched = await table("spectator");
  expect(perched.r.querySelector(".player")).toBeNull();
  expect(perched.reads).toHaveLength(0);
  perched.sock.deliver(hp("a1", -1, 3));
  perched.sock.deliver(added("r2"));
  await settle();
  expect(perched.reads).toHaveLength(0);
  expect(perched.r.textContent).not.toContain("Armour");
  const control = await table("player");
  expect(control.reads).toHaveLength(1);
  expect(control.r.querySelector(".player")).not.toBeNull();
});

// The answer is held by the app alone: no storage and no folded state has it.
test("qaDV: a drawn answer is in no browser storage and no fold", async () => {
  const { r, s, sock, reads } = await table("player");
  const local = stored(localStorage);
  const tab = stored(sessionStorage);
  expect(local).toContain("vtt.token");
  expect(tab).toContain("vtt.viewpoint.tok");
  const answer = {
    actor: "a1",
    derived: [{
      key: "ac", total: 48213,
      parts: [{ name: "Qwertz", value: 48200 }, { name: "Uiop", value: 13 }],
    }],
  };
  reads[0]!.body(answer);
  await settle();
  sock.deliver(hp("a1", -1, 3));
  await settle();
  reads[1]!.body(answer);
  await settle();
  expect(panel(r)).toContain("48213");
  expect(panel(r)).toContain("Qwertz");
  expect(stored(localStorage)).toBe(local);
  expect(stored(sessionStorage)).toBe(tab);
  for (const text of [stored(localStorage), stored(sessionStorage)]) {
    for (const word of ["48213", "48200", "Qwertz", "Uiop", "Armour"]) {
      expect(text).not.toContain(word);
    }
  }
  const state = plain(s?.state);
  expect(state).toContain("Lera");
  expect(state).toContain('"hp"');
  for (const word of ["48213", "48200", "Qwertz", "Uiop", '"ac"']) {
    expect(state).not.toContain(word);
  }
  const a1 = s?.state.Actors["a1"];
  expect(Object.keys(a1?.attributes ?? {})).toEqual([]);
  expect(Object.keys(a1?.resources ?? {})).toEqual(["hp"]);
  const log = plain(s?.events);
  expect(log).toContain("Lera");
  for (const word of ["48213", "Qwertz"]) expect(log).not.toContain(word);
});
