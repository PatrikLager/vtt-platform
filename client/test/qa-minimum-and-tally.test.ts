import { describe as group, expect, test } from "bun:test";
import { fromJson, toJson, type JsonValue } from "@bufbuild/protobuf";
import { EnvelopeSchema, type Envelope } from "../../contract/gen/ts/vtt/v1/events_pb";
import { fold, foldToDumpJSON } from "../src/fold";
import { FoldError } from "../src/state";

type Json = { [k: string]: JsonValue };
type Sheet = { resources?: Record<string, Json>; references?: Record<string, Json> };

const envs = (items: readonly unknown[]): Envelope[] => items.map((e) => fromJson(EnvelopeSchema, e as never));
const logOf = (...payloads: Json[]): Envelope[] =>
  envs(payloads.map((p, i) => ({ eventId: `e-${i + 1}`, sequence: String(i + 1), sessionId: "s-1", ...p })));
const sheetOf = (...payloads: Json[]): Sheet =>
  (JSON.parse(foldToDumpJSON(logOf(...payloads))) as { Actors: Record<string, Sheet> }).Actors["act-alba"]!;
const withPool = (pool: Json): Json => ({ actorAdded: { actor: { actorId: "act-alba", resources: { pool } } } });
const change = (c: Json): Json => ({ resourceChanged: { actorId: "act-alba", resource: "pool", ...c } });

function faultOf(...payloads: Json[]): string | undefined {
  try {
    fold(logOf(...payloads));
  } catch (e) {
    expect(e).toBeInstanceOf(FoldError);
    return (e as FoldError).message;
  }
  return undefined;
}

// Warning: DUMP is what `vtt state dump`'s printer wrote for LOG. Never edit
// it by hand; fold LOG in engine.Apply again.
const LOG: readonly unknown[] = [
  {"eventId": "e-1", "sequence": "1", "sessionId": "s-1", "sessionStarted": {"name": "Evening"}},
  {"eventId": "e-2", "sequence": "2", "sessionId": "s-1", "actorAdded": {"actor": {"actorId": "act-alba", "name": "Alba", "kind": "ACTOR_KIND_PARTY_MEMBER", "resources": {"pool": {"current": 5, "max": 9, "min": 2}, "debt": {"current": -1, "min": -4}, "wide": {"current": -2147483648, "min": -2147483648, "max": 2147483647}}, "references": {"r-none": {"entryId": "rope", "place": "belt"}, "r-zero": {"entryId": "rope", "place": "belt", "tally": 0}, "r-many": {"entryId": "lamp", "place": "bag", "state": "lit", "tally": 2147483647}}}}},
  {"eventId": "e-3", "sequence": "3", "sessionId": "s-1", "resourceAdded": {"actorId": "act-alba", "resource": "low", "value": {"min": -3}}},
  {"eventId": "e-4", "sequence": "4", "sessionId": "s-1", "resourceAdded": {"actorId": "act-alba", "resource": "zero", "value": {"current": 7, "max": -2}}},
  {"eventId": "e-5", "sequence": "5", "sessionId": "s-1", "resourceChanged": {"actorId": "act-alba", "resource": "pool", "delta": -9, "newValue": 2, "changed": -3, "spilledFrom": "debt"}},
  {"eventId": "e-6", "sequence": "6", "sessionId": "s-1", "resourceChanged": {"actorId": "act-alba", "resource": "pool", "delta": -1, "newValue": 2, "changed": 0}},
  {"eventId": "e-7", "sequence": "7", "sessionId": "s-1", "resourceChanged": {"actorId": "act-alba", "resource": "debt", "delta": -9, "newValue": -4, "changed": -3, "bufferOf": "nobody"}},
  {"eventId": "e-8", "sequence": "8", "sessionId": "s-1", "resourceChanged": {"actorId": "act-alba", "resource": "wide", "delta": 2147483647, "newValue": -1, "changed": 2147483647}},
  {"eventId": "e-9", "sequence": "9", "sessionId": "s-1", "resourceChanged": {"actorId": "act-alba", "resource": "zero", "delta": -99}},
  {"eventId": "e-10", "sequence": "10", "sessionId": "s-1", "resourceChanged": {"actorId": "act-alba", "resource": "low", "delta": -3, "newValue": -3}},
  {"eventId": "e-11", "sequence": "11", "sessionId": "s-1", "referenceAdded": {"actorId": "act-alba", "referenceId": "r-new", "reference": {"entryId": "coin", "place": "bag", "tally": -5}}},
  {"eventId": "e-12", "sequence": "12", "sessionId": "s-1", "referenceChanged": {"actorId": "act-alba", "referenceId": "r-none", "place": "bag", "tally": 0}},
  {"eventId": "e-13", "sequence": "13", "sessionId": "s-1", "referenceChanged": {"actorId": "act-alba", "referenceId": "r-zero", "place": "belt"}},
  {"eventId": "e-14", "sequence": "14", "sessionId": "s-1", "referenceChanged": {"actorId": "act-alba", "referenceId": "r-many", "place": "bag", "state": "lit", "tally": 4}},
  {"eventId": "e-15", "sequence": "15", "sessionId": "s-1", "useAsked": {"useId": "use-1", "soFar": {"actorId": "act-alba", "abilityId": "take", "targetIds": ["act-b"], "useId": "use-1", "untoldActorIds": ["act-b"]}, "given": [{"ordinal": 1, "name": "first", "referenceId": "r-9", "chosenNames": ["Coin"]}], "question": {"ordinal": 2, "name": "pick", "kind": "KIND_ITEM", "wording": "Which one?", "askedActorId": "act-alba", "sheetActorId": "act-b", "items": [{"referenceId": "r-1", "entryId": "rope", "name": "Rope", "place": "belt"}]}}},
];

const DUMP = String.raw`{
  "Actors": {
    "act-alba": {
      "actor_id": "act-alba",
      "name": "Alba",
      "resources": {
        "debt": {
          "current": -4,
          "min": -4
        },
        "low": {
          "current": -3,
          "min": -3
        },
        "pool": {
          "current": 2,
          "max": 9,
          "min": 2
        },
        "wide": {
          "current": -1,
          "max": 2147483647,
          "min": -2147483648
        },
        "zero": {
          "max": -2
        }
      },
      "kind": 1,
      "references": {
        "r-many": {
          "entry_id": "lamp",
          "place": "bag",
          "state": "lit",
          "tally": 4
        },
        "r-new": {
          "entry_id": "coin",
          "place": "bag",
          "tally": -5
        },
        "r-none": {
          "entry_id": "rope",
          "place": "bag",
          "tally": 0
        },
        "r-zero": {
          "entry_id": "rope",
          "place": "belt"
        }
      }
    }
  },
  "Conditions": {},
  "Notes": {},
  "Scenes": {},
  "Sessions": [
    {
      "ID": "s-1",
      "Name": "Evening",
      "StartSeq": 1,
      "EndSeq": 0
    }
  ],
  "Tokens": {},
  "Waiting": {
    "use_id": "use-1",
    "so_far": {
      "actor_id": "act-alba",
      "ability_id": "take",
      "target_ids": [
        "act-b"
      ],
      "use_id": "use-1",
      "untold_actor_ids": [
        "act-b"
      ]
    },
    "given": [
      {
        "ordinal": 1,
        "name": "first",
        "chosen_names": [
          "Coin"
        ],
        "reference_id": "r-9"
      }
    ],
    "question": {
      "ordinal": 2,
      "name": "pick",
      "kind": 7,
      "wording": "Which one?",
      "asked_actor_id": "act-alba",
      "sheet_actor_id": "act-b",
      "items": [
        {
          "reference_id": "r-1",
          "entry_id": "rope",
          "name": "Rope",
          "place": "belt"
        }
      ]
    }
  },
  "headSequence": 15
}
`;

const LOW = -2147483648;
const HIGH = 2147483647;
const BOUNDS = [LOW, LOW + 1, -7, -1, 0, 1, 7, HIGH - 1, HIGH];

group("qaEF: minimums and stated changes", () => {
  // VTT-1493 VTT-1497 VTT-1526
  test("qaEF: the dump of minimums, tallies and an item question is the server's", () => {
    expect(foldToDumpJSON(envs(LOG))).toBe(DUMP);
  });

  // VTT-1493 VTT-1497
  test("qaEF: folding the log leaves each entry as it was", () => {
    const log = envs(LOG);
    const whole = JSON.stringify(log.map((e) => toJson(EnvelopeSchema, e)));
    fold(log);
    expect(JSON.stringify(log.map((e) => toJson(EnvelopeSchema, e)))).toBe(whole);
  });

  // VTT-1493 VTT-1494
  test("qaEF: a change stops at the sheet's bounds and states only what it made", () => {
    const wrong: string[] = [];
    const seen = { stopped: 0, unstatable: 0, beyond: 0 };
    for (const min of BOUNDS)
      for (const max of BOUNDS) {
        if (max > 0 && min > max) continue;
        for (const current of BOUNDS)
          for (const delta of BOUNDS) {
            const floor = Math.max(current + delta, min);
            const want = max > 0 ? Math.min(floor, max) : floor;
            const made = want - current;
            const attempt = (ok: boolean, newValue: number, changed?: number): void => {
              const c: Json = changed === undefined ? { delta, newValue } : { delta, newValue, changed };
              const name = `${current} in ${min}..${max}: ${JSON.stringify(c)}`;
              const fault = faultOf(withPool({ current, min, max }), change(c));
              if ((fault === undefined) !== ok) wrong.push(`${name}: ${fault ?? "accepted"}`);
            };
            if (want > HIGH) {
              seen.beyond++;
              attempt(false, want | 0);
              attempt(false, HIGH);
              continue;
            }
            if (current + delta < min) seen.stopped++;
            attempt(true, want);
            const fits = made >= LOW && made <= HIGH;
            if (!fits) seen.unstatable++;
            attempt(fits, want, made | 0);
            if (fits && made < HIGH) attempt(false, want, made + 1);
            if (made !== delta) attempt(false, want, delta);
            if (made !== 0) attempt(false, want, 0);
            if (want > LOW) attempt(false, want - 1);
            if (want < HIGH) attempt(false, want + 1);
          }
      }
    expect(wrong).toEqual([]);
    expect(Math.min(seen.stopped, seen.unstatable, seen.beyond)).toBeGreaterThan(0);
  });

  // VTT-1493
  test("qaEF: a change leaves the sheet's bounds and every other resource as they were", () => {
    const actor = { actorAdded: { actor: { actorId: "act-alba", resources: { pool: { current: 9, min: 3 }, calm: { current: 1, min: 1, max: 2 } } } } };
    const after = sheetOf(actor, change({ delta: -4, newValue: 5, changed: -4 }), change({ delta: -4, newValue: 3, changed: -2, bufferOf: "calm", spilledFrom: "nobody" }));
    expect(after.resources).toEqual({ pool: { current: 3, min: 3 }, calm: { current: 1, min: 1, max: 2 } });
  });
});

group("qaEF: tallies", () => {
  const TALLIES: (number | undefined)[] = [undefined, 0, 3, LOW, HIGH];
  const stated = (tally: number | undefined): Json => (tally === undefined ? {} : { tally });
  for (const from of TALLIES)
    for (const to of TALLIES) {
      // VTT-1497
      test(`qaEF: a tally of ${from} changed to ${to}`, () => {
        const reference = { entryId: "rope", place: "belt", state: "coiled", ...stated(from) };
        const other = { entryId: "rope", place: "belt", tally: 0 };
        const start: Json = { actorAdded: { actor: { actorId: "act-alba", references: { "r-2": other } } } };
        const onSheet: Json = { actorAdded: { actor: { actorId: "act-alba", references: { "r-2": other, "r-1": reference } } } };
        const added: Json = { referenceAdded: { actorId: "act-alba", referenceId: "r-1", reference } };
        const moved: Json = { referenceChanged: { actorId: "act-alba", referenceId: "r-1", place: "bag", ...stated(to) } };
        const two = { entry_id: "rope", place: "belt", tally: 0 };
        for (const before of [[onSheet], [start, added]]) {
          expect(sheetOf(...before).references).toEqual({
            "r-1": { entry_id: "rope", place: "belt", state: "coiled", ...stated(from) }, "r-2": two,
          });
          expect(sheetOf(...before, moved).references).toEqual({
            "r-1": { entry_id: "rope", place: "bag", ...stated(to) }, "r-2": two,
          });
        }
      });
    }

  // VTT-1497
  test("qaEF: an unknown actor is refused before an id not held", () => {
    const sheet: Json = { actorAdded: { actor: { actorId: "act-alba", references: { "r-1": { entryId: "rope" } } } } };
    const fault = (actorId: string, referenceId: string): string =>
      faultOf(sheet, { referenceChanged: { actorId, referenceId, tally: 0 } }) ?? "accepted";
    expect(fault("act-zed", "r-9")).toContain("act-zed");
    expect(fault("act-zed", "r-9")).not.toContain("r-9");
    expect(fault("act-alba", "r-9")).toContain("r-9");
    expect(fault("act-alba", "r-1")).toBe("accepted");
  });
});
