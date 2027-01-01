import { test, expect } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { create, fromJson } from "@bufbuild/protobuf";
import { EnvelopeSchema, type Envelope } from "../../contract/gen/ts/vtt/v1/events_pb";
import { fold, foldToDumpJSON } from "../src/fold";
import { FoldError } from "../src/state";

// internal/engine/waiting_test.go and cmd/vtt/question_dump_test.go fold the
// same fixtures through the server's fold.

const testdata = (name: string) => readFileSync(join(import.meta.dir, "../../contract/testdata", name), "utf8");
const envelopes = (items: unknown[]): Envelope[] => items.map((e) => fromJson(EnvelopeSchema, e as never));
const log = () => envelopes(JSON.parse(testdata("question_log.json")) as unknown[]);

// VTT-1461
test("the fold holds the open question until it is replied to, broken off or closed", () => {
  const all = log();
  const question = (n: number) => fold(all.slice(0, n)).Waiting?.question?.wording;
  expect(question(3)).toBeUndefined();
  expect(question(4)).toBe("What does the <blow> do?");
  expect("Waiting" in fold(all.slice(0, 5))).toBe(false);
  expect(question(6)).toBe("How much?");
  for (const kind of ["useBrokenOff", "questionClosed"] as const) {
    const end = create(EnvelopeSchema, { sequence: 7n, payload: { case: kind, value: { useId: "use-1" } } as Envelope["payload"] });
    expect("Waiting" in fold([...all, end])).toBe(false);
  }
});

test("the dump of an open question is the one Go's writeDump writes", () => {
  expect(foldToDumpJSON(log())).toBe(testdata("question_dump.json"));
  expect(foldToDumpJSON(log().slice(0, 3))).not.toContain("Waiting");
});

// VTT-1462 VTT-1463
test("each question out of turn in the committed fixture, the client's fold refuses", () => {
  const refused = JSON.parse(testdata("question_refused.json")) as Record<"whileOpen" | "whileNone", unknown[]>;
  for (const [onto, items] of [[log(), refused.whileOpen], [log().slice(0, 3), refused.whileNone]] as const) {
    expect(items.length).toBeGreaterThan(0);
    for (const [i, e] of envelopes(items).entries()) {
      expect(() => fold([...onto, e]), `refused entry ${i}`).toThrow(FoldError);
    }
  }
});

test("the longest question and reply the server takes fold", () => {
  const [session, lera, crate, asked] = log();
  const u = asked!.payload;
  if (u.case !== "useAsked") throw new Error("fixture");
  u.value.useId = "u".repeat(128);
  u.value.question!.wording = "w".repeat(256);
  u.value.question!.options[0]!.label = "l".repeat(128);
  u.value.question!.options[0]!.name = "n".repeat(256);
  const reply = create(EnvelopeSchema, { sequence: 5n, payload: { case: "useReplied",
    value: { useId: u.value.useId, given: { ordinal: 1, text: "t".repeat(8192) } } } as Envelope["payload"] });
  expect("Waiting" in fold([session!, lera!, crate!, asked!, reply])).toBe(false);
});
