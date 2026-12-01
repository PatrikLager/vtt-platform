import { afterEach, test, expect } from "bun:test";
import { DERIVED_READ_LIMIT_MS, fetchDerived } from "../src/metadata";

// SPEC-012: what the window makes of each answer of GET /api/derived.

const realFetch = globalThis.fetch;
const realTimeout = AbortSignal.timeout;
afterEach(() => {
  globalThis.fetch = realFetch;
  AbortSignal.timeout = realTimeout;
});

interface Asked {
  url: string;
  auth: string;
}

function answering(respond: () => Response | Promise<Response>): Asked[] {
  const asked: Asked[] = [];
  globalThis.fetch = ((input: RequestInfo | URL, init?: RequestInit) => {
    asked.push({ url: String(input), auth: new Headers(init?.headers).get("Authorization") ?? "" });
    return Promise.resolve().then(respond);
  }) as typeof fetch;
  return asked;
}

const body = (actor: string, derived: unknown): Response =>
  new Response(JSON.stringify({ actor, derived }), { headers: { "content-type": "application/json" } });

// VTT-1196
test("fetchDerived asks /api/derived for the one actor, with the token as a Bearer header, and answers its values in order", async () => {
  const derived = [
    { key: "victor", total: 0, parts: [{ name: "Twice", value: 0 }] },
    { key: "uniform", why: "the sheet holds no \"alfa\"", missing: "alfa" },
  ];
  const asked = answering(() => body("a 1&x", derived));
  expect(await fetchDerived("http://table", "tok", "a 1&x")).toEqual(derived);
  expect(asked).toEqual([{ url: "http://table/api/derived?actor=a%201%26x", auth: "Bearer tok" }]);
});

// VTT-1197
test("fetchDerived answers null, and throws nothing, for a read that failed", async () => {
  for (const status of [404, 401, 403, 500]) {
    answering(() => new Response("gateway: no such actor", { status }));
    expect(await fetchDerived("http://table", "tok", "a1")).toBeNull();
  }
  answering(() => { throw new TypeError("network down"); });
  expect(await fetchDerived("http://table", "tok", "a1")).toBeNull();
  answering(() => new Response("not json", { status: 200 }));
  expect(await fetchDerived("http://table", "tok", "a1")).toBeNull();
});

// VTT-1197
test("fetchDerived answers null for an answer about another actor, or one holding no list", async () => {
  answering(() => body("a2", [{ key: "victor", total: 1, parts: [] }]));
  expect(await fetchDerived("http://table", "tok", "a1")).toBeNull();
  answering(() => new Response(JSON.stringify({ actor: "a1" })));
  expect(await fetchDerived("http://table", "tok", "a1")).toBeNull();
  answering(() => new Response("null"));
  expect(await fetchDerived("http://table", "tok", "a1")).toBeNull();
});

const GOOD = { key: "victor", total: 3, parts: [{ name: "Twice", value: 3 }] };
const ABSENT = { key: "uniform", why: "the sheet holds no \"alfa\"", missing: "alfa" };

// VTT-1197
test("fetchDerived answers a well formed list whole, an empty one and an entry with no parts among them", async () => {
  for (const derived of [[], [GOOD, ABSENT], [{ key: "victor", total: 0, parts: [] }], [{ key: "whiskey", why: "", fault: "Share" }]]) {
    answering(() => body("a1", derived));
    expect(await fetchDerived("http://table", "tok", "a1")).toEqual(derived as never);
  }
});

const MALFORMED: Array<[string, unknown]> = [
  ["derived is not an array", { 0: GOOD, length: 1 }],
  ["derived is a string", "victor"],
  ["an entry is null", [null]],
  ["an entry is a string", ["victor"]],
  ["an entry has no key", [{ total: 3, parts: [] }]],
  ["a key is not a string", [{ key: 7, total: 3, parts: [] }]],
  ["a total with no parts", [{ key: "victor", total: 3 }]],
  ["parts is null", [{ key: "victor", total: 3, parts: null }]],
  ["parts is not an array", [{ key: "victor", total: 3, parts: { 0: { name: "Twice", value: 3 }, length: 1 } }]],
  ["a part is null", [{ key: "victor", total: 3, parts: [null] }]],
  ["a part has no name", [{ key: "victor", total: 3, parts: [{ value: 3 }] }]],
  ["a part's name is not a string", [{ key: "victor", total: 3, parts: [{ name: 7, value: 3 }] }]],
  ["a part's value is a string", [{ key: "victor", total: 3, parts: [{ name: "Twice", value: "3" }] }]],
  ["a part's value is missing", [{ key: "victor", total: 3, parts: [{ name: "Twice" }] }]],
  ["a total is a string", [{ key: "victor", total: "3", parts: [] }]],
  ["a total is null", [{ key: "victor", total: null, parts: [] }]],
  ["an entry with neither a total nor why", [{ key: "victor" }]],
  ["why is not a string", [{ key: "victor", why: 7 }]],
];

for (const [name, derived] of MALFORMED) {
  // VTT-1197
  test(`fetchDerived answers null for a malformed answer: ${name}`, async () => {
    answering(() => body("a1", derived));
    expect(await fetchDerived("http://table", "tok", "a1")).toBeNull();
  });
}

// VTT-1197
test("one malformed entry among well formed ones makes the whole answer no answer", async () => {
  for (const bad of [null, { key: "whiskey", total: 2 }, { key: "whiskey" }]) {
    for (const derived of [[bad, GOOD, ABSENT], [GOOD, bad, ABSENT], [GOOD, ABSENT, bad]]) {
      answering(() => body("a1", derived));
      expect(await fetchDerived("http://table", "tok", "a1")).toBeNull();
    }
  }
});

// VTT-1197
test("fetchDerived sends its read with the time limit's signal, and answers null when it expires", async () => {
  const limits: number[] = [];
  const expiry = new AbortController();
  AbortSignal.timeout = (ms: number) => {
    limits.push(ms);
    return expiry.signal;
  };
  let sent: AbortSignal | null | undefined;
  globalThis.fetch = ((_input: RequestInfo | URL, init?: RequestInit) => {
    sent = init?.signal;
    return new Promise<Response>((_resolve, reject) => {
      init?.signal?.addEventListener("abort", () => reject(new DOMException("The operation timed out.", "TimeoutError")));
    });
  }) as typeof fetch;
  const read = fetchDerived("http://table", "tok", "a1");
  await Promise.resolve();
  expect(limits).toEqual([DERIVED_READ_LIMIT_MS]);
  expect(DERIVED_READ_LIMIT_MS).toBe(10_000);
  expect(sent).toBe(expiry.signal);
  let settled = false;
  void read.then(() => { settled = true; });
  await new Promise((r) => setTimeout(r, 0));
  expect(settled).toBe(false);
  expiry.abort(new DOMException("The operation timed out.", "TimeoutError"));
  expect(await read).toBeNull();
});
