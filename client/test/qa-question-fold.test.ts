import { describe as group, expect, test } from "bun:test";
import { fromJson, toJson, type JsonValue } from "@bufbuild/protobuf";
import { EnvelopeSchema, type Envelope } from "../../contract/gen/ts/vtt/v1/events_pb";
import { fold, foldToDumpJSON } from "../src/fold";
import { FoldError } from "../src/state";

type Json = { [k: string]: JsonValue };

const env = (seq: number, payload: Json): Envelope =>
  fromJson(EnvelopeSchema, { eventId: `e-${seq}`, sequence: String(seq), sessionId: "s-1", ...payload });

const logOf = (...payloads: Json[]): Envelope[] => payloads.map((p, i) => env(i + 1, p));

const BASE: Json[] = [
  { sessionStarted: { name: "Evening" } },
  { sceneCreated: { sceneId: "sc-1", name: "Hall", gridWidth: 5, gridHeight: 5 } },
  { actorAdded: { actor: { actorId: "a-1", name: "Ada" } } },
  { tokenPlaced: { tokenId: "t-1", sceneId: "sc-1", actorId: "a-1", position: { x: 1, y: 1 } } },
];

interface Parts {
  useId?: string;
  abilityId?: string;
  wording?: string;
  label?: string;
  name?: string;
  ordinal?: number;
}

const ask = (p: Parts = {}): Json => ({
  useAsked: {
    useId: p.useId ?? "use-1",
    soFar: { actorId: "a-1", abilityId: p.abilityId ?? "push", targetIds: ["b-1"] },
    question: {
      ordinal: p.ordinal ?? 2,
      name: "way",
      kind: "KIND_ONE",
      wording: p.wording ?? "Which way?",
      askedActorId: "a-1",
      options: [{ label: "one", name: "One" }, { label: p.label ?? "two", name: p.name ?? "Two" }],
    },
  },
});
const reply = (useId = "use-1", ordinal = 2, text = ""): Json => ({ useReplied: { useId, given: { ordinal, text } } });
const breakOff = (useId = "use-1"): Json => ({ useBrokenOff: { useId } });
const close = (useId = "use-1"): Json => ({ questionClosed: { useId } });

const ENDS: [string, (useId?: string) => Json][] = [
  ["replied", reply],
  ["broken off", breakOff],
  ["closed", close],
];

const waits = (log: Envelope[]): boolean => "Waiting" in (JSON.parse(foldToDumpJSON(log)) as object);

function refused(before: Json[], last: Json): void {
  expect(() => fold(logOf(...before))).not.toThrow();
  for (const f of [fold, foldToDumpJSON]) {
    let caught: unknown;
    try {
      f(logOf(...before, last));
    } catch (e) {
      caught = e;
    }
    expect(caught).toBeInstanceOf(FoldError);
  }
}

group("qaQF: an open question in the fold", () => {
  for (const [name, end] of ENDS) {
    // VTT-1461
    test(`qaQF: a question stands until it is ${name}`, () => {
      const during: Json[] = [
        { narrationAdded: { text: "meanwhile" } },
        { tokenHidden: { tokenId: "t-1" } },
        { abilityUsed: { actorId: "a-1", abilityId: "push", useId: "use-1" } },
      ];
      expect(waits(logOf(...BASE))).toBe(false);
      const open = fold(logOf(...BASE, ask(), ...during)) as unknown as { Waiting?: unknown };
      expect(open.Waiting).toBeDefined();
      expect(waits(logOf(...BASE, ask(), ...during))).toBe(true);
      expect(waits(logOf(...BASE, ask(), ...during, end()))).toBe(false);
      expect(waits(logOf(...BASE, ask(), end(), ask({ ordinal: 3 })))).toBe(true);

      const ended = JSON.parse(foldToDumpJSON(logOf(...BASE, ask(), end()))) as Json;
      const never = JSON.parse(foldToDumpJSON(logOf(...BASE))) as Json;
      expect({ ...ended, headSequence: 0 }).toEqual({ ...never, headSequence: 0 });
    });
  }

  // VTT-1461
  test("qaQF: folding a question leaves the entry as it was", () => {
    const log = logOf(...BASE, ask());
    const whole = JSON.stringify(log.map((e) => toJson(EnvelopeSchema, e)));
    fold(log);
    foldToDumpJSON(log);
    expect(JSON.stringify(log.map((e) => toJson(EnvelopeSchema, e)))).toBe(whole);
  });
});

const bytes = (s: string): number => new TextEncoder().encode(s).length;
const CHARS = ["a", "é", "€", "😀"];

function textOf(char: string, n: number): string {
  const s = char.repeat(Math.floor(n / bytes(char)));
  return s + "x".repeat(n - bytes(s));
}

interface Field {
  name: string;
  bound: number;
  empty: boolean;
  before: Json[];
  make: (s: string) => Json[];
}

const FIELDS: Field[] = [
  { name: "the use id of a question", bound: 128, empty: false, before: BASE, make: (s) => [ask({ useId: s })] },
  { name: "the use id of a reply", bound: 128, empty: false, before: BASE, make: (s) => [ask({ useId: s }), reply(s)] },
  { name: "the use id broken off", bound: 128, empty: false, before: BASE, make: (s) => [ask({ useId: s }), breakOff(s)] },
  { name: "the use id closed", bound: 128, empty: false, before: BASE, make: (s) => [ask({ useId: s }), close(s)] },
  { name: "the wording", bound: 256, empty: false, before: BASE, make: (s) => [ask({ wording: s })] },
  { name: "an option's label", bound: 128, empty: true, before: BASE, make: (s) => [ask({ label: s })] },
  { name: "an option's name", bound: 256, empty: true, before: BASE, make: (s) => [ask({ name: s })] },
  { name: "a reply's text", bound: 8192, empty: true, before: [...BASE, ask()], make: (s) => [reply("use-1", 2, s)] },
];

group("qaQF: each text is bounded in bytes", () => {
  for (const f of FIELDS) {
    for (const c of CHARS) {
      // VTT-1463
      test(`qaQF: ${f.name} of ${bytes(c)}-byte characters holds ${f.bound} bytes and no more`, () => {
        for (const n of [f.bound - 1, f.bound]) {
          expect(bytes(textOf(c, n))).toBe(n);
          expect(() => fold(logOf(...f.before, ...f.make(textOf(c, n))))).not.toThrow();
        }
        refused(f.before, f.make(textOf(c, f.bound + 1))[0]!);
        refused(f.before, f.make(textOf(c, f.bound) + c)[0]!);
      });
    }
    // VTT-1463
    test(`qaQF: ${f.name} ${f.empty ? "may" : "may not"} be empty`, () => {
      if (f.empty) expect(() => fold(logOf(...f.before, ...f.make("")))).not.toThrow();
      else refused(f.before, f.make("")[0]!);
    });
  }
});

group("qaQF: an entry out of turn is refused", () => {
  const long = "u".repeat(129);
  const none: [string, Json][] = [
    ["no ability", ask({ abilityId: "" })],
    ["nothing so far", { useAsked: { useId: "use-1", question: { ordinal: 1, wording: "?" } } }],
    ["no question", { useAsked: { useId: "use-1", soFar: { abilityId: "push" } } }],
    ["an empty entry", { useAsked: {} }],
    ["a reply to none", reply()],
    ["breaking off none", breakOff()],
    ["closing none", close()],
    ["an empty reply", { useReplied: {} }],
    ["an empty use id broken off", breakOff("")],
    ["an empty use id closed", close("")],
  ];
  for (const [name, p] of none) {
    // VTT-1462
    test(`qaQF: with none open, ${name}`, () => refused(BASE, p));
  }
  const one: [string, Json][] = [
    ["the same question", ask()],
    ["another use's question", ask({ useId: "use-2" })],
    ["another use's reply", reply("use-2")],
    ["another use broken off", breakOff("use-2")],
    ["another use's closing", close("use-2")],
    ["an id in other case", breakOff("USE-1")],
    ["an empty id replied", reply("")],
    ["an empty id broken off", breakOff("")],
    ["an empty id closed", close("")],
    ["a long id replied", reply(long)],
    ["a long id broken off", breakOff(long)],
    ["a long id closed", close(long)],
    ["a reply to the one before", reply("use-1", 1)],
    ["a reply to the one after", reply("use-1", 3)],
    ["a reply to no question", reply("use-1", 0)],
    ["a reply holding nothing", { useReplied: { useId: "use-1" } }],
  ];
  for (const [name, p] of one) {
    // VTT-1462
    test(`qaQF: with one open, ${name}`, () => refused([...BASE, ask()], p));
  }
});

const DUMPS: { name: string; log: string[]; want: string[] }[] = [
  {
    name: "a question with every field",
    log: [
      "{\"eventId\": \"e-1\", \"sequence\": \"1\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"sessionStarted\": {\"name\": \"Evening\"}}",
      "{\"eventId\": \"e-2\", \"sequence\": \"2\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"actorAdded\": {\"actor\": {\"actorId\": \"a-1\", \"name\": \"Ada\"}}}",
      "{\"eventId\": \"e-3\", \"sequence\": \"3\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"useAsked\": {\"useId\": \"u-<1>&\", \"soFar\": {\"actorId\": \"a-1\", \"abilityId\": \"push\", \"targetIds\": [\"b-1\", \"c-1\"], \"rolls\": [{\"expression\": \"2d6 + @caster.reach\", \"results\": [1, 6], \"total\": -7, \"sides\": [6, 6], \"targetId\": \"b-1\", \"operands\": [{\"scope\": \"SCOPE_CASTER\", \"kind\": \"KIND_NUMBER\", \"key\": \"reach\", \"value\": -14, \"parts\": [{\"name\": \"base\", \"value\": -14}, {\"name\": \"none\", \"value\": 0}]}], \"readings\": [{\"expression\": \"high(1)\", \"value\": 6, \"targetId\": \"c-1\", \"operands\": [{\"scope\": \"SCOPE_ITEM\", \"kind\": \"KIND_MAXIMUM\", \"key\": \"load\", \"value\": 3}]}]}], \"outcomeSummary\": \"a \\\"quoted\\\"\\\\ line\\n\\ttab\", \"outcomes\": [{\"targetId\": \"b-1\", \"result\": \"yes\", \"total\": 0}], \"compared\": [{\"expression\": \"1\", \"total\": 1}], \"referenceId\": \"r-1\", \"entryId\": \"rope\", \"lookups\": [{\"chart\": \"weights\", \"keys\": [{\"name\": \"k\", \"number\": 4}, {\"name\": \"w\", \"word\": \"big\", \"operands\": [{\"scope\": \"SCOPE_TARGET\", \"kind\": \"KIND_CATEGORY\", \"key\": \"size\", \"value\": 0, \"word\": \"big\", \"wordScope\": \"SCOPE_TARGET\"}]}], \"word\": \"heavy\", \"numbers\": [{\"name\": \"n\", \"value\": 2}, {\"name\": \"z\", \"value\": 0}], \"targetId\": \"b-1\"}], \"useId\": \"u-<1>&\", \"chosenTargetIds\": [\"d-1\"]}, \"given\": [{\"ordinal\": 1, \"name\": \"way\", \"option\": \"\", \"number\": 0, \"targetId\": \"\", \"text\": \"\", \"chosenNames\": [\"To the left\"]}, {\"ordinal\": 2, \"options\": [\"a\", \"b\"], \"chosenNames\": [\"A\", \"B\"]}, {\"ordinal\": 3, \"name\": \"who\", \"targetId\": \"d-1\"}, {\"ordinal\": 4, \"name\": \"say\", \"text\": \"\\u2028\\u2029\\u0001\\u007f \\ud83d\\ude00 <i>\"}], \"question\": {\"ordinal\": 5, \"name\": \"more\", \"kind\": \"KIND_SEVERAL\", \"wording\": \"Vilka v\\u00e4gar? \\u20ac <b> & 'c' \\b\\f\\r\", \"askedActorId\": \"b-1\", \"options\": [{\"label\": \"one\", \"name\": \"One & all\", \"cost\": {\"value\": 2, \"operands\": [{\"scope\": \"SCOPE_TARGET\", \"kind\": \"KIND_CURRENT\", \"key\": \"pool\", \"value\": 2}]}}, {\"label\": \"\", \"name\": \"\", \"cost\": {}}, {\"label\": \"two\", \"name\": \"Two\"}], \"conditions\": [{\"scope\": \"SCOPE_CASTER\", \"kind\": \"KIND_NUMBER\", \"key\": \"reach\", \"value\": 1}], \"budget\": {\"value\": 3}, \"atLeast\": {}, \"atMost\": {\"value\": -2147483648, \"operands\": [{}]}, \"targetIds\": [\"b-1\", \"c-1\"], \"aboutTargetId\": \"b-1\"}}}",
    ],
    want: [
      "{",
      "  \"Actors\": {",
      "    \"a-1\": {",
      "      \"actor_id\": \"a-1\",",
      "      \"name\": \"Ada\"",
      "    }",
      "  },",
      "  \"Conditions\": {},",
      "  \"Notes\": {},",
      "  \"Scenes\": {},",
      "  \"Sessions\": [",
      "    {",
      "      \"ID\": \"s-1\",",
      "      \"Name\": \"Evening\",",
      "      \"StartSeq\": 1,",
      "      \"EndSeq\": 0",
      "    }",
      "  ],",
      "  \"Tokens\": {},",
      "  \"Waiting\": {",
      "    \"use_id\": \"u-\\u003c1\\u003e\\u0026\",",
      "    \"so_far\": {",
      "      \"actor_id\": \"a-1\",",
      "      \"ability_id\": \"push\",",
      "      \"target_ids\": [",
      "        \"b-1\",",
      "        \"c-1\"",
      "      ],",
      "      \"rolls\": [",
      "        {",
      "          \"expression\": \"2d6 + @caster.reach\",",
      "          \"results\": [",
      "            1,",
      "            6",
      "          ],",
      "          \"total\": -7,",
      "          \"sides\": [",
      "            6,",
      "            6",
      "          ],",
      "          \"target_id\": \"b-1\",",
      "          \"operands\": [",
      "            {",
      "              \"scope\": 1,",
      "              \"kind\": 1,",
      "              \"key\": \"reach\",",
      "              \"value\": -14,",
      "              \"parts\": [",
      "                {",
      "                  \"name\": \"base\",",
      "                  \"value\": -14",
      "                },",
      "                {",
      "                  \"name\": \"none\"",
      "                }",
      "              ]",
      "            }",
      "          ],",
      "          \"readings\": [",
      "            {",
      "              \"expression\": \"high(1)\",",
      "              \"value\": 6,",
      "              \"target_id\": \"c-1\",",
      "              \"operands\": [",
      "                {",
      "                  \"scope\": 3,",
      "                  \"kind\": 3,",
      "                  \"key\": \"load\",",
      "                  \"value\": 3",
      "                }",
      "              ]",
      "            }",
      "          ]",
      "        }",
      "      ],",
      "      \"outcome_summary\": \"a \\\"quoted\\\"\\\\ line\\n\\ttab\",",
      "      \"outcomes\": [",
      "        {",
      "          \"target_id\": \"b-1\",",
      "          \"result\": \"yes\"",
      "        }",
      "      ],",
      "      \"compared\": [",
      "        {",
      "          \"expression\": \"1\",",
      "          \"total\": 1",
      "        }",
      "      ],",
      "      \"reference_id\": \"r-1\",",
      "      \"entry_id\": \"rope\",",
      "      \"lookups\": [",
      "        {",
      "          \"chart\": \"weights\",",
      "          \"keys\": [",
      "            {",
      "              \"name\": \"k\",",
      "              \"number\": 4",
      "            },",
      "            {",
      "              \"name\": \"w\",",
      "              \"word\": \"big\",",
      "              \"operands\": [",
      "                {",
      "                  \"scope\": 2,",
      "                  \"kind\": 4,",
      "                  \"key\": \"size\",",
      "                  \"word\": \"big\",",
      "                  \"word_scope\": 2",
      "                }",
      "              ]",
      "            }",
      "          ],",
      "          \"word\": \"heavy\",",
      "          \"numbers\": [",
      "            {",
      "              \"name\": \"n\",",
      "              \"value\": 2",
      "            },",
      "            {",
      "              \"name\": \"z\"",
      "            }",
      "          ],",
      "          \"target_id\": \"b-1\"",
      "        }",
      "      ],",
      "      \"use_id\": \"u-\\u003c1\\u003e\\u0026\",",
      "      \"chosen_target_ids\": [",
      "        \"d-1\"",
      "      ]",
      "    },",
      "    \"given\": [",
      "      {",
      "        \"ordinal\": 1,",
      "        \"name\": \"way\",",
      "        \"option\": \"\",",
      "        \"number\": 0,",
      "        \"target_id\": \"\",",
      "        \"text\": \"\",",
      "        \"chosen_names\": [",
      "          \"To the left\"",
      "        ]",
      "      },",
      "      {",
      "        \"ordinal\": 2,",
      "        \"options\": [",
      "          \"a\",",
      "          \"b\"",
      "        ],",
      "        \"chosen_names\": [",
      "          \"A\",",
      "          \"B\"",
      "        ]",
      "      },",
      "      {",
      "        \"ordinal\": 3,",
      "        \"name\": \"who\",",
      "        \"target_id\": \"d-1\"",
      "      },",
      "      {",
      "        \"ordinal\": 4,",
      "        \"name\": \"say\",",
      "        \"text\": \"\\u2028\\u2029\\u0001\u007f 😀 \\u003ci\\u003e\"",
      "      }",
      "    ],",
      "    \"question\": {",
      "      \"ordinal\": 5,",
      "      \"name\": \"more\",",
      "      \"kind\": 2,",
      "      \"wording\": \"Vilka vägar? € \\u003cb\\u003e \\u0026 'c' \\b\\f\\r\",",
      "      \"asked_actor_id\": \"b-1\",",
      "      \"options\": [",
      "        {",
      "          \"label\": \"one\",",
      "          \"name\": \"One \\u0026 all\",",
      "          \"cost\": {",
      "            \"value\": 2,",
      "            \"operands\": [",
      "              {",
      "                \"scope\": 2,",
      "                \"kind\": 2,",
      "                \"key\": \"pool\",",
      "                \"value\": 2",
      "              }",
      "            ]",
      "          }",
      "        },",
      "        {",
      "          \"cost\": {}",
      "        },",
      "        {",
      "          \"label\": \"two\",",
      "          \"name\": \"Two\"",
      "        }",
      "      ],",
      "      \"conditions\": [",
      "        {",
      "          \"scope\": 1,",
      "          \"kind\": 1,",
      "          \"key\": \"reach\",",
      "          \"value\": 1",
      "        }",
      "      ],",
      "      \"budget\": {",
      "        \"value\": 3",
      "      },",
      "      \"at_least\": {},",
      "      \"at_most\": {",
      "        \"value\": -2147483648,",
      "        \"operands\": [",
      "          {}",
      "        ]",
      "      },",
      "      \"target_ids\": [",
      "        \"b-1\",",
      "        \"c-1\"",
      "      ],",
      "      \"about_target_id\": \"b-1\"",
      "    }",
      "  },",
      "  \"headSequence\": 3",
      "}",
      "",
    ],
  },
  {
    name: "a question with almost none",
    log: [
      "{\"eventId\": \"e-1\", \"sequence\": \"1\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"sessionStarted\": {\"name\": \"Evening\"}}",
      "{\"eventId\": \"e-2\", \"sequence\": \"2\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"actorAdded\": {\"actor\": {\"actorId\": \"a-1\", \"name\": \"Ada\"}}}",
      "{\"eventId\": \"e-3\", \"sequence\": \"3\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"useAsked\": {\"useId\": \"u\", \"soFar\": {\"abilityId\": \"push\"}, \"given\": [{}], \"question\": {\"wording\": \"?\"}}}",
    ],
    want: [
      "{",
      "  \"Actors\": {",
      "    \"a-1\": {",
      "      \"actor_id\": \"a-1\",",
      "      \"name\": \"Ada\"",
      "    }",
      "  },",
      "  \"Conditions\": {},",
      "  \"Notes\": {},",
      "  \"Scenes\": {},",
      "  \"Sessions\": [",
      "    {",
      "      \"ID\": \"s-1\",",
      "      \"Name\": \"Evening\",",
      "      \"StartSeq\": 1,",
      "      \"EndSeq\": 0",
      "    }",
      "  ],",
      "  \"Tokens\": {},",
      "  \"Waiting\": {",
      "    \"use_id\": \"u\",",
      "    \"so_far\": {",
      "      \"ability_id\": \"push\"",
      "    },",
      "    \"given\": [",
      "      {}",
      "    ],",
      "    \"question\": {",
      "      \"wording\": \"?\"",
      "    }",
      "  },",
      "  \"headSequence\": 3",
      "}",
      "",
    ],
  },
  {
    name: "a question replied to",
    log: [
      "{\"eventId\": \"e-1\", \"sequence\": \"1\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"sessionStarted\": {\"name\": \"Evening\"}}",
      "{\"eventId\": \"e-2\", \"sequence\": \"2\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"actorAdded\": {\"actor\": {\"actorId\": \"a-1\", \"name\": \"Ada\"}}}",
      "{\"eventId\": \"e-3\", \"sequence\": \"3\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"useAsked\": {\"useId\": \"u-<1>&\", \"soFar\": {\"actorId\": \"a-1\", \"abilityId\": \"push\", \"targetIds\": [\"b-1\", \"c-1\"], \"rolls\": [{\"expression\": \"2d6 + @caster.reach\", \"results\": [1, 6], \"total\": -7, \"sides\": [6, 6], \"targetId\": \"b-1\", \"operands\": [{\"scope\": \"SCOPE_CASTER\", \"kind\": \"KIND_NUMBER\", \"key\": \"reach\", \"value\": -14, \"parts\": [{\"name\": \"base\", \"value\": -14}, {\"name\": \"none\", \"value\": 0}]}], \"readings\": [{\"expression\": \"high(1)\", \"value\": 6, \"targetId\": \"c-1\", \"operands\": [{\"scope\": \"SCOPE_ITEM\", \"kind\": \"KIND_MAXIMUM\", \"key\": \"load\", \"value\": 3}]}]}], \"outcomeSummary\": \"a \\\"quoted\\\"\\\\ line\\n\\ttab\", \"outcomes\": [{\"targetId\": \"b-1\", \"result\": \"yes\", \"total\": 0}], \"compared\": [{\"expression\": \"1\", \"total\": 1}], \"referenceId\": \"r-1\", \"entryId\": \"rope\", \"lookups\": [{\"chart\": \"weights\", \"keys\": [{\"name\": \"k\", \"number\": 4}, {\"name\": \"w\", \"word\": \"big\", \"operands\": [{\"scope\": \"SCOPE_TARGET\", \"kind\": \"KIND_CATEGORY\", \"key\": \"size\", \"value\": 0, \"word\": \"big\", \"wordScope\": \"SCOPE_TARGET\"}]}], \"word\": \"heavy\", \"numbers\": [{\"name\": \"n\", \"value\": 2}, {\"name\": \"z\", \"value\": 0}], \"targetId\": \"b-1\"}], \"useId\": \"u-<1>&\", \"chosenTargetIds\": [\"d-1\"]}, \"given\": [{\"ordinal\": 1, \"name\": \"way\", \"option\": \"\", \"number\": 0, \"targetId\": \"\", \"text\": \"\", \"chosenNames\": [\"To the left\"]}, {\"ordinal\": 2, \"options\": [\"a\", \"b\"], \"chosenNames\": [\"A\", \"B\"]}, {\"ordinal\": 3, \"name\": \"who\", \"targetId\": \"d-1\"}, {\"ordinal\": 4, \"name\": \"say\", \"text\": \"\\u2028\\u2029\\u0001\\u007f \\ud83d\\ude00 <i>\"}], \"question\": {\"ordinal\": 5, \"name\": \"more\", \"kind\": \"KIND_SEVERAL\", \"wording\": \"Vilka v\\u00e4gar? \\u20ac <b> & 'c' \\b\\f\\r\", \"askedActorId\": \"b-1\", \"options\": [{\"label\": \"one\", \"name\": \"One & all\", \"cost\": {\"value\": 2, \"operands\": [{\"scope\": \"SCOPE_TARGET\", \"kind\": \"KIND_CURRENT\", \"key\": \"pool\", \"value\": 2}]}}, {\"label\": \"\", \"name\": \"\", \"cost\": {}}, {\"label\": \"two\", \"name\": \"Two\"}], \"conditions\": [{\"scope\": \"SCOPE_CASTER\", \"kind\": \"KIND_NUMBER\", \"key\": \"reach\", \"value\": 1}], \"budget\": {\"value\": 3}, \"atLeast\": {}, \"atMost\": {\"value\": -2147483648, \"operands\": [{}]}, \"targetIds\": [\"b-1\", \"c-1\"], \"aboutTargetId\": \"b-1\"}}}",
      "{\"eventId\": \"e-4\", \"sequence\": \"4\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"useReplied\": {\"useId\": \"u-<1>&\", \"given\": {\"ordinal\": 5}}}",
    ],
    want: [
      "{",
      "  \"Actors\": {",
      "    \"a-1\": {",
      "      \"actor_id\": \"a-1\",",
      "      \"name\": \"Ada\"",
      "    }",
      "  },",
      "  \"Conditions\": {},",
      "  \"Notes\": {},",
      "  \"Scenes\": {},",
      "  \"Sessions\": [",
      "    {",
      "      \"ID\": \"s-1\",",
      "      \"Name\": \"Evening\",",
      "      \"StartSeq\": 1,",
      "      \"EndSeq\": 0",
      "    }",
      "  ],",
      "  \"Tokens\": {},",
      "  \"headSequence\": 4",
      "}",
      "",
    ],
  },
];

group("qaQF: the dump of a question is the one both folds write", () => {
  for (const d of DUMPS) {
    // VTT-1461
    test(`qaQF: the dump of ${d.name}`, () => {
      const log = d.log.map((l) => fromJson(EnvelopeSchema, JSON.parse(l) as JsonValue));
      expect(foldToDumpJSON(log).split("\n")).toEqual(d.want);
    });
  }
});
