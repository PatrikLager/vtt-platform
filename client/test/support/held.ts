// A sheet that holds abilities by reference, for a test of what a panel offers.

import type { PlaceDef } from "../../src/metadata";
import type { Reference } from "../../src/state";

/** NOVEMBER is a place that holds abilities. */
export const NOVEMBER: PlaceDef = {
  key: "november", name: "November", description: "", forms: [], abilities: true, copies: false, states: [],
};

/** abilityRefs answers a reference in NOVEMBER to each of ids, under the id `n-<id>`. */
export function abilityRefs(...ids: string[]): Record<string, Reference> {
  return Object.fromEntries(ids.map((id) => [`n-${id}`, { entryId: id, place: NOVEMBER.key, state: "" }]));
}
