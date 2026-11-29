# A sheet's actions come through its references, and an ability reads the item it is used with — report

Ticket: `docs/superpowers/specs/2026-11-27-a-sheets-actions-come-through-its-references-design.md`.
Plan: `docs/superpowers/plans/2026-11-27-a-sheets-actions-come-through-its-references.md`.
Branch `feat/a-sheets-actions-come-through-its-references` from main
`bf67d34`. Commits: `fb7bc61` (Task 0: the ticket, the plan, the register),
`a390c1e` (Task 1: places that hold abilities, and references to them),
`fd8393f` (Task 2: an ability's item, and the use that names it), `6db1e97`
(Task 3: conformance), `a1d29a0` (Task 4: the read surface), `a7d6350` (Task
5: give and take leave), `476cce7` (Task 6: in play and on the read surface),
`adfaf92` (Task 7: where a sheet enters), `e0e62d2` (Task 8: the panel),
`72b8449` (Task 9: adding and removing an ability carries its resource),
`ad9926f` (Task 10: the console), `1cd4216` (Task 11: the old list and its
events leave), `b752178` (Task 12: the content), `d098ae8` (Task 13's comment
ledger) and `e71889b` (Task 13's answer to the mutation gate).

The last code commit is `e71889b`. It came after the ledger commit and
changes a test file alone, `internal/rules/ability_item_test.go`, adding
the case the mutation gate asked for (item 9), so the product code at
`e71889b` is the code `b752178` left, and the gate's green run is on
`e71889b`. `d098ae8` changes `tools/comment-ceilings.txt` and the helper docs
of `internal/perceive/sheet_log_internal_test.go`. Every code reference below
is to `e71889b`.

This is the third of the tickets the owner split ADR-012 step 1 item 5 into
on 2026-11-24: 5a (`docs/reports/2026-11-24-a-ruleset-declares-forms-and-a-catalogue.md`),
5b (`docs/reports/2026-11-25-a-sheet-refers-to-the-catalogue.md`) and 5c,
this one. No specification is new (D20). The specification task that follows
this report moves the ticket's list: SPEC-007, SPEC-012, SPEC-013, SPEC-015,
SPEC-016, SPEC-018, SPEC-021, SPEC-022, SPEC-024, SPEC-025, SPEC-026, SPEC-027
and SPEC-028. SPEC-015 moves although the plan's G15 says it does not (under
"The plan's gaps").

## Done looks like

1. [x] **An ability names where its item comes from.** An ability file may
   declare `"item": {"place", "form"}` (`AbilityItem` and `CompiledPower.Item`
   in `internal/rules/format.go`). `compilePower` reads it before any of the
   ability's bindings, and the ability's expressions read `@item.<key>`, a
   third scope (`ScopeItem`, `internal/rules/expr.go`). After the catalogue
   loads, `checkItemEntries` (`internal/rules/compile.go`) reads every entry
   of an item's form.
   - Kept, and none for an ability that names none:
     `internal/rules/ability_item_test.go#TestTheFixtureKeepsEachAbilitysItemAndNoneForOneNamingNone`,
     in VTT-1082's cell. R6, the loader keeping the item, was refused at the
     sort as a rule of its own.
   - Refused, naming the file and `item.place` or `item.form`, for a place
     absent, empty, undeclared or holding abilities and for a form absent,
     empty or not held there:
     `TestAnAbilitysItemMustNameAPlaceOfEntriesAndAFormItHolds`;
     read before the usage and every binding,
     `TestAnAbilitysItemIsReadBeforeItsUsageAndItsBindings` (VTT-1082).
   - An expression reading the item in an ability that names none, and
     `#item`: `TestAnAbilityNamingNoItemThatReadsAnItemIsRefused` and
     `TestAnItemReadAsAResourceIsRefused` (VTT-1083). A key the item's form
     does not list: `TestAnItemKeyTheItemsFormDoesNotListIsRefused`
     (VTT-1084). The item read in a roll, a vs and a delta:
     `TestAnAbilityReadsItsItemInARollAVsAndADelta`.
   - Beyond the item, by G5 and D5 (principle 25): a form no entry has,
     `TestAnItemOfAFormNoEntryHasIsRefused` (VTT-1087); an entry of the form
     that holds, after what it extends, no value for a key the ability reads,
     `TestAnEntryOfTheItemsFormHoldingNoValueForAKeyTheAbilityReadsIsRefused`
     and `TestAnEntryHoldsTheValuesItExtendsForTheKeysAnAbilityReads`
     (VTT-1088); `item` a reserved word for a property key and a condition
     id, `TestAPropertyKeyThatIsAScopeWordIsRefused` (VTT-1085, succeeding
     VTT-626) and `TestAConditionWhoseIDIsAScopeWordIsRefused` (VTT-1086).
   - Beyond the item, by OD-3 B (D21): a targeting reach bound to
     `@item.<key>`, kept as `Targeting.RangeFrom`,
     `TestAReachBoundToTheItemIsKeptAsTheKeyItReads`, and refused where the
     ability names no item, the form does not list the key, or another field
     reads the parameter,
     `TestAReachBoundToTheItemIsRefusedUnlessTheFormListsItAndOnlyTheRangeReadsIt`
     (VTT-1093; `e71889b` added its case of a roll reading the reach after
     another parameter). An entry whose reach is absent or negative,
     `TestAnEntryWhoseReachIsAbsentOrNegativeIsRefused` (VTT-1094).
   - The schema: `TestTheAbilitySchemaDescribesAnItemAsAPlaceAndAForm`
     (VTT-1082's cell), and for the atom schema's range parameter,
     `TestTheAtomSchemaSaysATargetingRangeParamMayBeBoundToTheItem`, under no
     row.
   - Independently: `internal/rules/qa_ability_item_test.go`.
   - On `bf67d34` these tests do not build: `internal/rules` declares no
     `AbilityItem`, `ScopeItem` or `RangeFrom` there (`git grep` at
     `bf67d34`). The plan's P1 measured there that an ability file holding
     `item` is refused as `json: unknown field "item"` and that `rules.Parse`
     refuses `@item.x` as `unknown scope "item"`.
2. [x] **A use names its item, and the resolution reads it.**
   `UseAbility.reference_id` is field 4 of `vtt.v1.UseAbility`
   (`contract/vtt/v1/commands.proto`), added. `Ruleset.ItemFault`
   (`internal/rules/sheet.go`) answers the first way a use's reference does
   not fit its ability, and `rules.Resolve` asks it right after it finds the
   caster, before the targets, the resource and the range (D21), then
   evaluates each `@item` against the reference's entry's `Values`, after
   what the entry extends (`EvalScoped` takes the item's values).
   - The reading:
     `internal/rules/use_through_item_test.go#TestOneAbilityUsedThroughTwoEntriesRollsEachEntrysValues`,
     `TestAUseReadsItsItemInAVsAndInAnUnconditionalDelta` and
     `TestEvalScopedReadsAnItemRefFromTheItemsValues` (VTT-1089); a reach
     taken from the item is the entry's value after what it extends,
     `TestAReachTakenFromTheItemIsTheValueTheUsesEntryHolds` and
     `TestAReachTakenFromTheItemIsReadAfterWhatTheEntryExtends` (VTT-1095).
   - Answered with an error and no events, in `rules`:
     `TestItemFaultAnswersEachWayAUsesReferenceDoesNotFitItsAbility`,
     `TestItemFaultAnswersNilForAReferenceThatFitsAndForAnAbilityDrawingNone`
     and `TestTheItemIsReadBeforeTheTargetsTheResourceAndTheRange`
     (VTT-1090).
   - With a ruleset served, for every role, each of the ticket's refusals and
     no append:
     `internal/gateway/use_by_reference_test.go#TestEachRoleIsRefusedEachWayAUsesReferenceDoesNotFitAnAbilityTheSheetHolds`,
     which also resolves each fitting use (VTT-1103's cell), and the item
     ability resolved through each fitting reference,
     `internal/gateway/qa_use_by_reference_test.go#TestQAURAnItemAbilityResolvesThroughEachFittingReference`
     (VTT-1090's cell).
   - The round trip:
     `contract/roundtrip_test.go#TestUseAbilityNamingAReferenceRoundTrips`
     and `contract/events.test.ts`'s "a use_ability naming a reference
     round-trips with it" (VTT-1091). The tool does not require it:
     `tools/toolgen/main_test.go#TestUseAbilityDocumentsItsReferenceAndDoesNotRequireIt`
     (VTT-1092).
   - The tests use forms and keys of their own, such as `zulu`, `yankee`,
     `quebec` and `romeo` (the plan's "For Phase 4a").
   - Independently: `internal/rules/qa_ability_item_test.go`,
     `tools/toolgen/qa_use_ability_reference_test.go` and
     `internal/gateway/qa_use_by_reference_test.go`.
   - On `bf67d34` the rules tests do not build (no `ItemFault`), and the
     plan's P1 measured there that `protojson` refuses a `UseAbility` holding
     `referenceId` as an unknown field.
3. [x] **What a sheet is offered follows what it holds.**
   `Ruleset.UseFault` refuses a use of an ability the sheet holds by no
   reference in a place that holds abilities, in VTT-690's words, and then
   answers `ItemFault`'s; `handleUseAbility` (`internal/gateway/ruleset.go`)
   asks it for every role before `Resolve`, and `rules.Offers` is gone.
   `abilitiesReadBy` (`internal/gateway/metadata.go`) answers a player the
   abilities `Ruleset.AbilitiesOf` reads from their sheets' references,
   whether or not an ability's item is there (D7).
   - The refusal:
     `internal/rules/use_fault_test.go#TestUseFaultRefusesAnAbilityTheSheetHoldsByNoReferenceInAPlaceThatHoldsAbilities`,
     `internal/gateway/use_by_reference_test.go#TestEachRoleIsRefusedAUseOfAnAbilityTheSheetHoldsByNoReference`
     and, through the MCP server,
     `cmd/vtt/mcp_ruleset_e2e_test.go#TestMCPUseAbilityTheCastersSheetDoesNotNameIsAToolError`
     (VTT-1103).
   - After a `remove_reference` of the item, or a `change_reference` moving
     it to another place, a use through it is refused, and through the
     others resolves:
     `internal/gateway/use_by_reference_test.go#TestAUseResolvesThroughEachFittingReferenceAndIsRefusedOnceItIsRemovedOrMoved`
     (VTT-1104).
   - The panel offers an item ability once per reference it fits and for no
     other: `client/test/panel-item-offers.test.ts`'s "an ability held by
     reference is offered once, or once per reference to an entry of its
     item's form" and "a reference to another form, to no catalogue entry,
     or in another place carries no item offer" (VTT-1120). The panel reads
     the sheet the window holds, so a reference removed or moved stops its
     offer at the next draw.
   - A player's `/api/ruleset`, whether or not the item is there (the owner,
     2026-11-25):
     `internal/gateway/ruleset_read_by_reference_test.go#TestAPlayerReadsTheAbilitiesTheirSheetsHoldByReferenceWhetherOrNotTheirItemIsThere`
     (VTT-1105, succeeding VTT-691).
   - A limited ability held by reference without its resource:
     `internal/gateway/use_by_reference_test.go#TestEachRoleIsRefusedALimitedAbilityHeldByReferenceWithoutTheResourceItSpends`
     (VTT-1110, succeeding VTT-804).
   - Independently: `internal/gateway/qa_use_by_reference_test.go`,
     `internal/mcp/qa_get_ruleset_player_read_test.go` and
     `client/test/qa-panel-by-reference.test.ts`.
   - On `bf67d34` the plan's P1 measured that `rules.Offers` answers true for
     an actor whose `ability_ids` names the ability and which holds no
     reference, and false for one holding it only by reference; the client
     there has no `offersFor`.
4. [x] **A sheet's abilities are its references.** A place may declare
   `"abilities": true` (`Place.Abilities`); it names no form, and a reference
   in it names an ability by its id in `entry_id` (D1, D2).
   `Ruleset.ReferenceFault` reads such a reference against the ruleset's
   abilities, and every other place as before; `Ruleset.AbilitiesOf` answers
   the abilities such references name, in byte order, each once. A declared
   sheet need not show such a place, and a section may not name one (D3).
   dnd45e-minimal declares `powers` and tavern-brawl `moves`.
   - The format:
     `internal/rules/places_holding_abilities_test.go#TestAPlaceHoldingAbilitiesLoadsNamingNoForm`
     and `TestAPlaceHoldingAbilitiesThatNamesAFormIsRefused` (VTT-1076);
     `TestAPlaceDeclaringNoAbilitiesHoldsEntriesAndMustNameAForm` (VTT-1077,
     succeeding VTT-1017);
     `TestASectionShowingAPlaceThatHoldsAbilitiesIsRefused` (VTT-1078);
     `TestASheetNeedNotShowAPlaceThatHoldsAbilities` (VTT-1079, succeeding
     VTT-1020); `TestTheSchemaDescribesAPlaceThatHoldsAbilities` (VTT-1081).
   - The reference:
     `TestReferenceFaultReadsAReferenceInAPlaceHoldingAbilitiesAsNamingAnAbility`
     and `TestSheetReferenceFaultReadsEachReferenceByWhatItsPlaceHolds`
     (VTT-1080, succeeding VTT-1037); the copies rule there, in words that
     call it an ability, `TestTheCopiesRuleHoldsInAPlaceThatHoldsAbilities`
     (VTT-1155).
   - Where a sheet enters, a reference naming no ability of the ruleset is
     refused as that reference, before the spend rule: `add_actor`,
     `internal/gateway/add_actor_by_reference_test.go#TestAddActorReadsAnActorsSheetInD9sOrder`
     (VTT-1111 to VTT-1113); `adventure.Load`,
     `internal/adventure/actor_ability_references_test.go#TestAnActorFilesReferencesAreReadInD9sOrder`
     (VTT-1115, VTT-1116); `vtt serve`,
     `cmd/vtt/campaign_reference_fit_test.go#TestACampaignActorsReferencesAreReadBeforeTheSpendRule`
     (VTT-1118's cell).
   - An `add_actor` holding an ability by reference, then used through its
     item: `client/e2e/conditions.spec.ts`'s "a DM's window names a condition
     a hit applies on its dot, its Story, its Events panel and its removal
     button". An adventure's actor file:
     `internal/rules/qa_shipped_items_test.go#TestQASIAdventureActorsUseEveryAbilityTheyHoldThroughTheirSheet`
     (VTT-1143's cell) and `client/e2e/table.spec.ts`'s "a player's ability
     reaches the creature they aim it at". An `add_reference` makes it
     usable and a `remove_reference` refused:
     `cmd/vtt/mcp_reference_resource_e2e_test.go#TestMCPAnAbilityAddedWithItsResourceIsUsedAndRemovedWithIt`
     (VTT-1126's cell); a player's read follows both,
     `internal/gateway/ruleset_by_role_test.go#TestAPlayersReadFollowsAReferenceToAnAbilityAddedAndRemoved`
     (VTT-1105).
   - No event names an ability under `ability_ids`: the contract holds no
     `Actor.ability_ids`, `AbilityGiven` or `AbilityTaken`, and reserves
     their numbers,
     `contract/contract_test.go#TestTheContractHoldsNoAbilityListOrItsEventsAndReservesTheirNumbers`
     (VTT-1141); nor `GiveAbility` or `TakeAbility`,
     `TestTheContractHoldsNoGiveOrTakeAndReservesTheirNumbers` (VTT-1102). An
     adventure actor file holding `ability_ids` is refused as an unknown
     field (`actorJSON` in `internal/adventure/load.go` has no such field),
     and `git grep -n -E 'ability_ids|abilityIds' -- adventures scenarios
     rulesets` prints nothing.
   - Independently: `internal/rules/qa_ability_places_test.go`,
     `internal/gateway/qa_add_actor_spend_by_reference_test.go`,
     `internal/adventure/qa_actor_spend_by_reference_test.go` and
     `client/test/qa-panel-by-reference.test.ts`.
   - On `bf67d34` `rules.Place` has no `Abilities` and `ReferenceFault`
     refuses a reference naming an ability, in either of dnd45e's places, as
     an entry the catalogue does not hold (the plan's P1).
5. [x] **What an ability spends stays with the sheet.** The rules of
   2026-11-15 read the abilities a sheet holds by reference.
   `Ruleset.SheetSpendFault(refs, resources)` answers, under field
   `references`, the first reference to a limited ability whose resource the
   sheet lacks, and then, under `resources`, the first resource some ability
   spends and none the sheet holds does; `SheetAbilityFault` is gone (D9).
   `AddReference.resources` is field 4 of `vtt.v1.AddReference`, added, and a
   removal of an ability appends its batch through `handleRemoveReference`
   and `removalBatch` (`internal/gateway/reference_change.go`, D10).
   - Where a sheet enters: `add_actor`,
     `internal/gateway/add_actor_by_reference_test.go#TestAddActorRefusesAnActorHoldingByReferenceALimitedAbilityWithoutItsResource`,
     `TestAddActorRefusesAnActorHoldingAResourceNoAbilityItHoldsByReferenceSpends`
     and `TestAddActorAppendsAnActorHoldingByReferenceALimitedAbilityBesideItsResource`
     (VTT-1114); `adventure.Load`,
     `internal/adventure/actor_ability_references_test.go#TestAnActorFileHoldingByReferenceALimitedAbilityWithoutItsResourceIsRefused`
     and its siblings (VTT-1117); `vtt serve`,
     `cmd/vtt/campaign_ability_references_fit_test.go#TestACampaignWhoseActorsHoldByReferenceAbilitiesBreakingTheSpendRuleIsNotServed`
     (VTT-1118). The rule itself:
     `internal/rules/spend_fault_test.go#TestSheetSpendFaultNamesTheFirstReferenceToAnAbilityWithoutItsResourceThenTheFirstOrphan`
     and `TestSheetSpendFaultReadsOnlyReferencesInPlacesHoldingAbilities`.
   - An addition carries the resource's value, 0 included:
     `internal/gateway/reference_resource_internal_test.go#TestAnAdditionCarryingTheResourceItsAbilitySpendsAppendsTheReferenceThenTheResource`
     and `TestAnAdditionCarryingItsResourceWithAnEmptyValueAddsItAtZero`
     (VTT-1126). Refused, appending nothing: carrying none,
     `TestAnAdditionOfALimitedAbilityWhoseResourceTheSheetLacksCarryingNoneIsRefused`
     (VTT-1127); a resource the sheet holds,
     `TestAnAdditionCarryingAResourceTheSheetHoldsIsRefusedAndLeavesItAtItsValue`
     (VTT-1128); a key the ability does not spend,
     `TestAnAdditionCarryingAKeyItsReferencedAbilityDoesNotSpendIsRefused`
     (VTT-1129); any resource with no ruleset served,
     `TestWithNoRulesetAnAdditionCarryingAnyResourceIsRefused` (VTT-1130);
     their order, `TestAnAdditionIsRefusedForTheFirstFaultInOrder`
     (VTT-1147).
   - A removal takes the resource no ability left on the sheet spends, and
     nothing else:
     `internal/gateway/reference_resource_internal_test.go#TestARemovalOfAnAbilityTakesTheResourceNoAbilityItsSheetStillHoldsSpends`
     and `TestARemovalOfAnAbilityTakesNoResourceItsSheetDoesNotHold`
     (VTT-1132); a shared resource stays,
     `cmd/vtt/mcp_reference_resource_e2e_test.go#TestMCPARemovalKeepsAResourceAnotherAbilityTheSheetHoldsSpends`
     and `internal/gateway/qa_reference_resource_test.go#TestQARSRemovingOneOfTwoReferencesToAnAbilityKeepsItsResource`.
     A removal opens with the `RulesetNamed` SPEC-026's writer puts first,
     `internal/gateway/reference_resource_internal_test.go#TestARemovalOfAnAbilityNamesTheServedRulesetFirstWhenTheLogNamesNoneOrAnother`
     (VTT-1133), and none under the ruleset the log last names (VTT-1148).
   - With no ruleset served, no actor is refused against the spend rule by
     reference (VTT-1163, succeeding VTT-778).
   - Independently: `internal/rules/qa_spend_by_reference_test.go`, the
     QASB files of item 4, `internal/gateway/qa_reference_resource_test.go`
     and `internal/mcp/qa_add_reference_current_test.go`.
   - On `bf67d34` `SheetSpendFault` takes ability ids and its callers pass
     `ability_ids` (the plan's check 2), and `AddReference` carries no
     resources.
6. [x] **The panel and the console.** `client/src/player.ts`'s `offersFor`
   answers an `Offer` per ability the sheet holds by reference, and per
   fitting reference for an item ability; `armedOffer` answers the armed
   pair; `reachOf` its reach; `holdsAbilities` whether the window knows a
   place to hold abilities. `client/src/view/player.ts` draws the offers;
   `client/src/commands.ts`'s `useAbility` takes the reference and
   `addReference` the resources; `client/src/view/dm.ts`'s Catalogue group
   offers the window's abilities for a place that holds them.
   - The panel: "an ability held by reference is offered once, or once per
     reference to an entry of its item's form" and "the panel draws each
     offer once, in the list's order then by reference id, in every acting
     window" in `client/test/panel-item-offers.test.ts` (VTT-1120,
     VTT-1121); "a button reads its ability's name, else id, and through a
     reference an em dash and its entry's name, else id" (VTT-1122); "a
     target's press sends the armed ability through its reference, and
     disarms" and "an ability naming no item is sent with no reference"
     (VTT-1123); "an ability reaching from its item aims as far as the armed
     reference's entry holds" (VTT-1125); "with no sheet declared, no section
     is drawn for a place the window knows to hold abilities" (VTT-1124). A
     board click with an armed pair sends no move: `client/test/app.test.ts`'s
     "a player's board click with an ability armed sends nothing, and moves
     once it is disarmed" (VTT-1162).
   - The console: `client/test/dm-reference-abilities.test.ts`'s "for a
     place that holds abilities the addition offers the window's abilities,
     by name else id, in place of its entries" and "a sheet's reference to
     an ability reads as the ability, by name else id, and its removal asks
     first" (VTT-1140); "an ability that spends a resource the sheet lacks
     shows a current and a max field, named as the window names the
     resource" (VTT-1139, VTT-1159); the value checks, VTT-1157, VTT-1158,
     VTT-1160 and VTT-1161.
   - Independently: `client/test/qa-panel-by-reference.test.ts` and
     `client/test/qa-console-ability.test.ts`.
   - On `bf67d34` they fail: with `client/test/panel-item-offers.test.ts` and
     `client/test/dm-reference-abilities.test.ts` from `e71889b` copied into
     a copy of `bf67d34` made with `git archive`, `env -u CLAUDECODE bun test`
     of those files passes none of their tests. The first does not load, "Export
     named 'armedOffer' not found in module" `client/src/player.ts`; each test
     of the second fails in that tree's `client/src/view/dm.ts`, "undefined
     is not an object (evaluating 'a.abilityIds.includes')".
7. [x] **The agent is told.**
   - `use_ability`: its description says that a use of an ability the
     acting actor's sheet does not hold by reference is refused whatever the
     caller's role, that a use of an item ability names the reference, and
     what is refused of it,
     `tools/toolgen/main_test.go#TestUseAbilitySaysAUseTheSheetDoesNotHoldByReferenceIsRefusedAndWhatItsReferenceRefuses`
     (VTT-1108, succeeding VTT-701); its schema documents `referenceId` and
     does not require it (VTT-1092).
   - `get_ruleset` (`getRulesetDescription`, `internal/mcp/ruleset_tool.go`):
     `internal/mcp/ruleset_tool_test.go#TestGetRulesetSaysWhatAnAbilitysItemIsAndThatAUseNamesItsReference`,
     `TestGetRulesetSaysAnAbilitysTargetingRangeMayBeItsItems` and
     `TestGetRulesetSaysAPlaceMayHoldAbilities` (VTT-1101), and
     `TestGetRulesetSaysWhichAbilitiesEachRoleReads` (VTT-1109, succeeding
     VTT-694).
   - `add_actor`:
     `tools/toolgen/main_test.go#TestAddActorSaysASheetHoldsAnAbilityAsAReference`
     (VTT-1119, succeeding VTT-700),
     `TestAddActorSaysAnActorUsesOnlyTheAbilitiesItsSheetHoldsByReference`
     (VTT-1145, succeeding VTT-729) and
     `TestAddActorSaysASpentResourceIsHeldExactlyWhileAnAbilitySpendingItIsHeldByReference`
     (VTT-1146, succeeding VTT-786).
   - `add_reference` and `remove_reference`:
     `TestAddAndRemoveReferenceSayHowAnAbilityComesAndGoesWithItsResource`
     and `TestTheReferenceToolsSayWhatTheyChangeWhatTheyRefuseAndWhoMayUseThem`
     (VTT-1136); `resources` documented and not required,
     `TestAddReferenceDocumentsItsResourcesAndDoesNotRequireThem` (VTT-1138);
     the MCP tool refuses a current with no value before it sends anything,
     `internal/mcp/resource_current_internal_test.go#TestAddReferenceArgumentsRefuseACurrentWithNoValueNamingTheActor`
     (VTT-1137).
   - The guides:
     `internal/rules/conformance/shipped_guides_say_how_test.go#TestEachShippedGuideSaysHowASheetHoldsAnAbilityAndHowAUseNamesItsItem`
     (VTT-1144); dnd45e-minimal's guide gains "Attacking with a weapon".
   - `cmd/vtt/tools.json`, `contract/gen/tools/tools.json` and
     `contract/testdata/expected_tools.json` are regenerated:
     `tools/toolgen/main_test.go#TestToolsMatchGolden` and `check:drift`.
   - Independently: `tools/toolgen/qa_use_ability_reference_test.go`,
     `internal/mcp/qa_ruleset_item_description_test.go`,
     `internal/mcp/qa_get_ruleset_player_read_test.go` and
     `internal/rules/qa_shipped_items_test.go`'s guide tests.
   - On `bf67d34` no tool description or guide names an ability's item (the
     plan's check 2), so each sentence test fails there.
8. [x] **The shipped rulesets use it.** dnd45e-minimal (`"version": "2"`)
   declares `melee_weapon` (with `reach`) and `ranged_weapon` (with `range`)
   in place of `weapon`, `wielded` and `carried` holding both, and `powers`
   holding abilities. Longsword Strike, Staggering Blow and Goblin Scimitar
   draw a `melee_weapon` from `wielded`; Crossbow Shot, Goblin Shortbow and
   Hunter's Flurry a `ranged_weapon` from `wielded`; each binds `prof` to
   `@item.proficiency`, its damage dice to
   `(@item.damage_dice)d(@item.damage_die)` and its reach to the item's, and
   adds only its own. Rally draws none. goblin-ambush's fighter wields the
   longsword and the crossbow and its archer the shortbow and the scimitar;
   tavern-brawl declares `moves`, and cellar-rats' actors hold their
   abilities there.
   - The attacks read their item:
     `internal/rules/conformance/shipped_attacks_read_items_test.go#TestEveryShippedAttackNamesItsItemAndReadsItsBonusDiceAndReachFromIt`
     and `TestTheAttackCheckSeesANumberWhereTheItemHasTheValue` (VTT-1143);
     each attack resolved through invented entries of its form,
     `internal/rules/qa_shipped_items_test.go#TestQASIEachItemAbilityReadsItsBonusDiceAndReachFromTheEntryItGoesThrough`.
   - The numbers stand only in the catalogue:
     `git grep -n -E '"prof": [0-9]|1d[0-9]+ *\+' -- rulesets/dnd45e-minimal/abilities`
     prints only `rally.json`'s recovery, and
     `git grep -n -E '"(reach|distance)": [0-9]' -- rulesets/dnd45e-minimal/abilities`
     only `rally.json`'s reach (D21). The first search is the one the plan
     wrote as Task 12's condition, which said it prints nothing (under
     "Deviations").
   - The conformance suites load them:
     `internal/rules/conformance/conformance_test.go#TestConformanceOverRulesetsGlob`
     and
     `internal/adventure/conformance/conformance_test.go#TestConformanceOverAdventuresGlob`.
     Each adventure's `goldens/compiled-batch.json` names its actors'
     abilities among their references, in `powers` or `moves`; R28 was
     refused at the sort, the golden comparison holding it, and
     `internal/adventure/conformance/qa_shipped_references_test.go#TestQASRTheCompiledGoldenNamesEveryActorsReferences`
     reads it.
   - The scenarios: `internal/harness/fold_golden_test.go#TestFoldGoldenCorpus`
     folds their `state.json`, and
     `cmd/vtt/scenario_goldens_test.go#TestScenarioGoldenStreamsHaveNotDrifted`
     holds their `stream.json`.
   - On `bf67d34` `ReferenceFault` refuses a reference naming an ability
     (the plan's P1), so neither suite could load an actor holding one, and
     every shipped actor names its abilities in `ability_ids` (the plan's
     check 2).
9. [x] **The gate.** `task check` and `task e2e` are green on `e71889b`.
   - `task check` on `e71889b` ends `TASK_EXIT=0`; `check:mutation` ends
     "zero unadjudicated survivors" over the packages it measures, the
     mutants that timed out counted as killed and named as not measured, as
     the gate prints them: an `INCREMENT_DECREMENT` in
     `internal/perceive/projection.go`, others of that kind in
     `internal/sight/sight.go`, and a `CONDITIONALS_NEGATION` in
     `internal/mcp/server.go`, the same ones the second run on `d098ae8`
     named. `check:comments` is clean, with notices for files whose comment
     share stands above their ceiling with no comment line added.
   - `task e2e` on `e71889b` exited 0, as the controller's run of it printed
     (`rc=0`); the run's log holds no exit status. The log shows every test
     passing but the one the suite skips by `test.skip`,
     `client/e2e/handover.spec.ts`'s "a network drop while the table plays
     on ends in a Reconnect", skipped since `bafaa27` and not touched here.
   - The gate ran on `d098ae8` before it. The controller stopped the first
     run during `check:mutation`, as the disk neared full; every step before
     it was green. The owner then ruled, on 2026-11-29, "rensa båda och kör
     grinden igen" (clear both and run the gate again): the Go module cache
     and the npm cache were cleared, and Docker was not touched. The second
     run was red at `check:mutation` alone: a mutant of
     `FindAllStringSubmatch(src, -1)` in `placeholderUses`
     (`internal/rules/compile.go`), which gremlins reports as both
     `INVERT_NEGATIVES` and `ARITHMETIC_BASE`, survived unadjudicated, since
     every case of VTT-1093's refusal test put `{reach}` first in its field.
     `e71889b` adds a case whose roll reads `{reach}` after another
     parameter, and with `-1` changed to `+1` by hand only that case is red
     (`e71889b`'s message). Task 2's breaks and its review did not reach
     that mutant; the gate did, so it escaped nothing past the gate, and
     `docs/verification-debt.md` gains no entry for it.
   - The comment ledger: `python3 tools/check-comments.py --write-ledger`
     ran in `d098ae8`, after Task 12, and not again. No row is raised; the
     rows of the files give and take and the old list took with them are
     dropped; the new files get rows; and the row of
     `internal/perceive/ability_internal_test.go` moves with its helpers to
     `sheet_log_internal_test.go` (`d098ae8`'s message). `e71889b` adds
     test lines and no comment, and `check:comments` passes on it.
   - The client's stored mutation report is out of date: `task check`
     printed that it measured `d1ff728`, named the tickets added since, this
     one among them, and judged no client report (SPEC-023). A full run,
     `task check:ts-mutation:full`, is the owner's to ask for.
   - `check:breaking` reports, and exits 0 before a release (rule 3): the
     deleted `GiveAbility`, `TakeAbility`, `AbilityGiven` and `AbilityTaken`,
     `ClientCommand`'s fields 37 and 38, `Actor`'s field 10 and `Envelope`'s
     fields 36 and 37, each now `reserved` by number.
   - The bundle: `cmd/vtt/webdist` is rebuilt and committed in `fd8393f`,
     `a7d6350`, `e0e62d2`, `ad9926f` and `1cd4216`; `a1d29a0` changed the
     client's types alone. `check:drift` finds it current on `e71889b`.

## What the rules became

The ticket's rules, each with what it became:
- An ability that names an item names a place the ruleset declares and a
  form that place holds, and reads only keys that form lists; any other is
  refused when the ruleset loads: VTT-1082 (the place and the form),
  VTT-1083 (`@item` with no item, and `#item`), VTT-1084 (a key the form
  does not list); beyond it, VTT-1087 and VTT-1088 (G5, D5), VTT-1085 and
  VTT-1086 (the reserved word), and VTT-1093 and VTT-1094 (a reach from the
  item, D21).
- A use of an ability that names an item names a reference the actor holds,
  in that place, to an entry of that form; any other use of it is refused
  and appends nothing: VTT-1090 (`Resolve`) and VTT-1103 (the gateway, for
  every role, "before any refusal of its item"); VTT-1104 (after a removal
  or a move).
- A use of an ability that names no item names no reference: VTT-1090's
  last clause.
- A resolution through a reference reads that reference's entry's values,
  after what it extends: VTT-1089, and VTT-1095 for a reach.
- An ability that names an item is offered once for each reference it fits,
  and only while the sheet holds one: VTT-1120 to VTT-1122 (the panel),
  VTT-1103 and VTT-1104 (the refusal of a use). A player's `/api/ruleset`
  answers what their sheets hold, item or none (VTT-1105, D7, G3), and the
  watchable set the abilities held (VTT-1106, VTT-1107, D8).
- A sheet's abilities are reached through its references, and no other list
  on the sheet names them: VTT-1076 to VTT-1081 and VTT-1155 (places and
  references), VTT-1111 to VTT-1113, VTT-1115 and VTT-1116 (where a sheet
  enters), VTT-1141 and VTT-1102 (the contract).
- A limited ability reached through a reference spends a resource the sheet
  holds, a sheet holding an orphan resource is refused where it enters, and
  a removal takes the resource no remaining ability spends: VTT-1114,
  VTT-1117 and VTT-1118 (where a sheet enters), VTT-1110 (a use), VTT-1126
  to VTT-1131 and VTT-1147 (an addition), VTT-1132 to VTT-1135 and VTT-1148
  (a removal), VTT-1149 and VTT-1150 (a batch's stamps and its sequence),
  VTT-1163 (none of it with no ruleset served).
- The tools' descriptions and the guides say how an ability's item is
  named: VTT-1092, VTT-1101, VTT-1108, VTT-1109, VTT-1119, VTT-1136 to
  VTT-1138, VTT-1144, VTT-1145 and VTT-1146.

Beyond the ticket's rules: VTT-1091 (the round trip); VTT-1096, VTT-1097 and
VTT-1156 (conformance); VTT-1098 to VTT-1100 (the read surface); VTT-1123 to
VTT-1125 and VTT-1162 (the panel); VTT-1139, VTT-1140 and VTT-1157 to
VTT-1161 (the console); VTT-1143 (the content); VTT-1151 to VTT-1154 and
VTT-1164 (the projection's rules restated without ability ids).

### The plan's labels, and what turned each red

Each break is named as the task's commit message names it; each was applied,
seen red and restored.

| Plan | Id | Red under |
|---|---|---|
| R1 | VTT-1076, VTT-1077 | forms accepted on a place holding abilities; `Abilities` not kept; `forms: []` kept as written (`a390c1e`) |
| R2 | VTT-1078, VTT-1079 | the section refusal dropped; the every-place skip dropped or widened (`a390c1e`) |
| R3 | VTT-1080 | an ability id read in every place, or any id accepted in a place holding abilities; the state skipped or read first (`a390c1e`) |
| R3 | VTT-1155 | the copies noun reverted (`a390c1e`) |
| R5 | VTT-1081 | the schema's arms loosened (`a390c1e`) |
| R7 | VTT-1082 | each refusal dropped; the item read after the usage; the schema text reverted (`fd8393f`) |
| R8 | VTT-1083, VTT-1084 | each refusal dropped; `#item` accepted; the item not passed to a roll, a vs or a delta; the single-actor item words dropped (`fd8393f`) |
| R9 | VTT-1085, VTT-1086 | `item` let through as a key or a condition id (`fd8393f`) |
| R10 | VTT-1087, VTT-1088 | each refusal dropped (`fd8393f`) |
| R11 | VTT-1089 | extends ignored; the item not passed to a roll, a vs or a delta (`fd8393f`) |
| R12 | VTT-1090 | each refusal dropped; `ItemFault` run after the range check (`fd8393f`) |
| R14 | VTT-1091, VTT-1092 | the tool's override and doc dropped (`fd8393f`); the round-trip tests do not build on `bf67d34`, whose `UseAbility` has no `reference_id` |
| R41 | VTT-1093, VTT-1094 | each refusal dropped (`fd8393f`); `-1` made `+1` in `placeholderUses` (`e71889b`) |
| R42 | VTT-1095 | the target checked against the ability's own reach (`fd8393f`) |
| R15 | VTT-1096, VTT-1097 | smoke through the first entry only; entries in map order; no entry named; no `reference_id` sent, or no golden references built; no state for a place that names states (`6db1e97`) |
| R15 | VTT-1156 | the walk dropped, run before `Resolve`, run on the roll, vs and effects too, or on an outcome reading no item; the cost not spent, spent twice or added; the 32-bit bound dropped or moved by one at either end; a walk failure under `Resolve`'s prefix; no branch named (`6db1e97`) |
| R16 | VTT-1098, VTT-1099 | `item` null for an ability naming none; `item` dropped or its place and form swapped; `forms` null; `abilities` dropped or false (`a1d29a0`) |
| R43 | VTT-1100 | `range` beside `rangeFrom`; no `range` for a range of 0; `rangeFrom` dropped (`a1d29a0`) |
| R43 | VTT-1125 | targets by the ability's own range when it reads the item's; the heading's own range; targets with no reach, or an inherited value as one; the item's place ignored (`e0e62d2`) |
| R17 | VTT-1101 | each new sentence of the description dropped (`a1d29a0`) |
| R18 | VTT-1102 | no break: a deletion, held by the descriptor tests and by the new contract test, which fails on `a1d29a0` (`a7d6350`) |
| R19 | VTT-1103 | `UseFault` reading a reference in any place, or not asking `ItemFault`; the refusal skipped for a player or for the DM; asked after `Resolve` (`476cce7`) |
| R20 | VTT-1104 | a moved reference still fitting (`476cce7`) |
| R21 | VTT-1105 | the read surface answering by items or by `ability_ids` (`476cce7`) |
| R22 | VTT-1106, VTT-1107 | the set filled with no ruleset, unsorted, or for an actor not controlled; re-sent at an entry's change (`476cce7`); a seat's set sent after a batch opening with a `RulesetNamed` (`72b8449`) |
| R23 | VTT-1108, VTT-1109 | each description sentence dropped (`476cce7`) |
| D6 | VTT-1110 | the resource refusal dropped (`476cce7`) |
| R24 | VTT-1111 to VTT-1114 | the spend rule run before the references; an entry's reference counted as an ability, in either half; the reason without its reference; the references half dropped; the spend rule reading `ability_ids` again; `add_actor` without the spend rule (`adfaf92`) |
| R25 | VTT-1115 to VTT-1117 | the spend rule run before the references at `adventure.Load`; an adventure file allowed to hold `ability_ids`; `Compile` writing them (`adfaf92`) |
| R26 | VTT-1118 | the spend rule run before the references at `vtt serve` (`adfaf92`) |
| R27 | VTT-1119, VTT-1145, VTT-1146 | each schema sentence dropped or reverted (`adfaf92`) |
| R29 | VTT-1120 to VTT-1122 | one button per ability; offers by `abilityIds`; a reference outside a place of abilities, an entry of another form, or one the catalogue lacks, offered; insertion order; a label without its entry (`e0e62d2`) |
| R30 | VTT-1123 | no reference sent, or the builder dropping it; arming by the ability alone; a press that does not arm its reference (`e0e62d2`) |
| R31 | VTT-1124 | the abilities place drawn on the default page (`e0e62d2`) |
| Task 8 | VTT-1162 | the board-click guard reading the old predicate, or handed no abilities on the player's or the DM's path (`e0e62d2`) |
| R32 | VTT-1126, VTT-1127, VTT-1131 | each addition refusal dropped; an empty value read as not carried; the resource event first (`72b8449`) |
| R33 | VTT-1128 to VTT-1130, VTT-1147 | each addition refusal dropped; adjacent pairs swapped; the held id moved after the copies or the resource rules (`72b8449`) |
| R34 | VTT-1132 to VTT-1135, VTT-1148 to VTT-1150 | a shared resource taken; no `RulesetNamed` after a switch; a `RulesetNamed` on an addition; an event unstamped; the batch's last sequence answered; `remove_reference` not dispatched; an unheld resource removed; every reference read as an ability's (`72b8449`) |
| R35 | VTT-1136 to VTT-1138 | each description clause dropped; the MCP refusal dropped; `resources` required, in the schema and in the gateway (`72b8449`) |
| R36 | VTT-1139, VTT-1140, VTT-1157 to VTT-1161 | the fields shown for an at-will ability, or for one whose resource the sheet holds; a removal unasked; resources sent for a choice with no fields, or an earlier choice's value kept; the key for a resource that has a name; a non-integer current, a non-integer max, and each 32-bit bound accepted; entries offered for the abilities place and abilities for an entry place; the chooser not refilled; the fields not following a change; the builder dropping resources (`ad9926f`) |
| R37 | VTT-1141 | field 36 reused for a probe message; each of 10, 36 and 37 unreserved, or reserved under a name; `ability_ids` restored (`1cd4216`) |
| R37 | VTT-1142 | withdrawn on 2026-11-28 by the owner's ruling; its tests left with it |
| R37 | VTT-1151, VTT-1153, VTT-1154 | an attribute's value, the unseen form or the name dropped from the added-again match; an actor with nothing reshaped at a kind change; resources or references dropped from a kind change; a reference entry drawn in the Story (`1cd4216`) |
| Task 11 | VTT-1163, VTT-1164 | `1cd4216` names no break for these, nor for VTT-1152: each restates a row whose rule continues (VTT-778, VTT-1068, VTT-784) |
| R38 | VTT-1143 | a number, or the power's own dice, reach or distance, bound where the item has the value; an attack reading the wrong key of its item; a melee attack drawing the ranged form (`b752178`) |
| R39 | VTT-1144 | a guide sentence or statblock unmoved (`b752178`) |

Refused at the sort (Task 0), each held elsewhere: R4 (`AbilitiesOf`, how
and not what; `a390c1e`'s breaks of it, repeating, unsorted, reading every
place or `[]` for none, were each red); R6 (the loader keeping the item,
observed by VTT-1089 and VTT-1098); R13 (`UseFault`'s order, merged into
VTT-1103's "before any refusal of its item"); R15's compiled dump naming the
item (the compiled golden is its pin); R18's "no tool, builder or console
control sends them" (nothing left to observe); R25's file holding
`ability_ids` and `Compile` carrying the references (the decoder's
unknown-field refusal, and 5b's rows); R28 (the adventure conformance
suite's golden comparison); R40 (VTT-733 stays true as worded under D8, and
its other half is VTT-1107). Their labels are not reused.

Added after Task 0: VTT-1155 (Task 1's review); VTT-1156 (Task 3's
adjudication); VTT-1157 to VTT-1161 (Task 5's ruling); VTT-1162 (Task 8's
review); VTT-1163 and VTT-1164 (Task 11). The plan's Ids bullet names each.

Withdrawn, each in the task that made it false, in VTT-625's words ("False
as worded …", "Narrower than …", "Succeeded by"):
- Task 1: VTT-1017 for VTT-1077, VTT-1020 for VTT-1079, VTT-1037 for
  VTT-1080.
- Task 2: VTT-626 for VTT-1085, narrower once `item` is a reserved scope
  word too.
- Task 5: VTT-716, VTT-718, VTT-764, VTT-766, VTT-768, VTT-800 and VTT-990
  with no successor; VTT-729 for VTT-1145, VTT-730 for VTT-1140, VTT-735
  and VTT-785 for VTT-1136, VTT-760 to VTT-763 for VTT-1126 to VTT-1129,
  VTT-765 for VTT-1130, VTT-787 for VTT-1137, VTT-788 for VTT-1139, VTT-789
  and VTT-805 to VTT-808 for VTT-1157 to VTT-1161, VTT-799 for VTT-1149,
  VTT-801 for VTT-1147, VTT-988 for VTT-1133, VTT-989 for VTT-1148, VTT-991
  for VTT-1132, VTT-992 for VTT-1150.
- Task 6: VTT-690 for VTT-1103, VTT-691 for VTT-1105, VTT-694 for
  VTT-1109, VTT-701 for VTT-1108, VTT-731 for VTT-1106, VTT-1031 for
  VTT-1107, VTT-804 for VTT-1110.
- Task 7: VTT-684 for VTT-1042, VTT-688 for VTT-1044 with VTT-1080, VTT-700
  for VTT-1119, VTT-748 with no successor, VTT-750 for VTT-1112 with
  VTT-1080, VTT-751 for VTT-1115 with VTT-1080, VTT-775 for VTT-1114,
  VTT-776 for VTT-1117, VTT-777 for VTT-1118, VTT-786 for VTT-1146,
  VTT-1039 for VTT-1112, VTT-1040 for VTT-1111, VTT-1043 for VTT-1115,
  VTT-1070 for VTT-1113, VTT-1072 for VTT-1116.
- Task 8: VTT-439 for VTT-1125, VTT-441 for VTT-1123, VTT-695 for
  VTT-1120, VTT-843 for VTT-1121, VTT-846 for VTT-1122, VTT-1056 for
  VTT-1124.
- Task 9: VTT-1046 for VTT-1131, VTT-1048 for VTT-1134, VTT-1050 for
  VTT-1135, VTT-1051 for VTT-1136.
- Task 11: VTT-683, VTT-689, VTT-698, VTT-704, VTT-705, VTT-715, VTT-717,
  VTT-720 to VTT-722, VTT-724, VTT-727, VTT-737, VTT-738, VTT-741 to
  VTT-744, VTT-746, VTT-747, VTT-749 and VTT-813 with no successor;
  VTT-778 for VTT-1163, VTT-783 for VTT-1151, VTT-784 for VTT-1152,
  VTT-1029 for VTT-1154, VTT-1067 for VTT-1153, VTT-1068 for VTT-1164; and
  VTT-1142, by the owner's ruling of 2026-11-28 ("Not a rule").

Every withdrawal is dated 2026-11-27 but VTT-1142's, dated 2026-11-28.
`git grep` of the withdrawn ids over `internal`, `cmd`, `client`, `tools`,
`contract`, `rulesets`, `adventures` and `scenarios` prints nothing; the
specifications still cite them (under "What could not be established").

Reworded on the branch, before merge: VTT-1076 and VTT-1081, to "declares
`abilities` true" (Task 1's review; committed at Task 0 and cited nowhere
else); VTT-1096, to name the first entry in byte order (Task 3); VTT-1147,
with the held reference id in its list and "not carried" for its sixth case
(Task 9's review, M1); VTT-1119, to say what the reference refuses (Task
7's review, N5).

Kept as worded: VTT-732, VTT-733, VTT-734, VTT-752 and VTT-758 (OD-1 A),
VTT-828, VTT-1021, VTT-1059 and VTT-1066.

## The open decisions

- **OD-1. Is a player told when the DM gives a character an ability, or
  takes one away? A, told, as today (2026-11-27).** The window's message
  stays, fed by the watchable set, which now carries the abilities a
  controlled party member holds by reference (D8, VTT-1106); a change to a
  reference to an entry sends no new set (VTT-1107), so no player is told of
  an item. VTT-733 holds as worded.
- **OD-2. Does a campaign played before this change keep its characters'
  abilities? A, no (2026-11-27).** The old list and its events left the
  contract (`1cd4216`), their numbers reserved (D13, VTT-1141). This breaks
  principle 5 by the owner's decision: what those events said is lost.
  On 2026-11-28 the owner ruled that the platform is not in production, has
  no users and keeps no backward compatibility before release, so how a log
  written before this change opens is no rule: VTT-1142 is withdrawn, and
  no test or probe of an old log is kept.
- **OD-3. Does a bow's reach come from the bow? B, yes (2026-11-27).** The
  owner answered "som med alla utrusting, så ska utrustingen hålla sina
  värden, om värdet sedan hämtas från regelverket -longsword på bladet,
  pekar på regelverket, där all utrusting har sina värden, eller hur har vi
  tänkt?" (as with all equipment, the equipment is to hold its values, if
  the value is then fetched from the ruleset: a longsword on the sheet
  points at the ruleset, where all equipment has its values, or how did we
  think of it?), read as B and told to him so. D21 carries it: VTT-1093 to
  VTT-1095, VTT-1100 and VTT-1125.

## The owner's rulings this work stands on

- 2026-11-27, at the scoping: the ability reads its item ("Förmågan läser
  sitt föremål": it names the place and the form it draws an item from, is
  offered only while such an item is there, and a use names which item); and
  one ticket, its tasks committed separately.
- 2026-11-27, at the sign-off: OD-1 A, OD-2 A, OD-3 as above, and the rest
  "Godkänd" (approved), with the withdrawal of `give_ability` and
  `take_ability` named to him as a break of principle 5 (D11).
- 2026-11-28, during Task 11: no production, no users, no backward
  compatibility (VTT-1142 withdrawn); it also answers that a removed command
  needs no polite refusal for an old client. The same day, during Task 12,
  on his word the controller edited the archer's line of
  `scenarios/goldens/adventure-night/state.json`, from `act-archer.json`
  (`b752178`'s message).
- 2026-11-29, at the gate: the Go module cache and the npm cache cleared to
  give the gate room.
- Earlier rulings applied: 2026-11-24, equipment values are ours to choose,
  and the platform reads any form, key and value as data, so the tests use
  invented keys; 2026-11-25, a thief is not announced: no player is told
  that their character gained or lost an item; 2026-11-15, an ability is
  given with its value, 0 a value; 2026-11-14, a player is told of a give or
  a take (VTT-733); 2026-11-08, no value the DM did not write; 2026-11-06,
  sight decides; 2026-10-21, a near-theoretical edge case gets no code, test
  or debt; 2026-09-04, no migration, the old solution deleted first;
  2026-08-27, no gate work.

## Rule 9

The ticket records MapTool's answer and the plan's rule-9 section completes
it (G1), read at RPTool `63862e4` (the plan's P7). MapTool's core has no
item (5b's P15). The owner's rule framework keeps the weapon a character
holds in the token property `EquippedWeapon`, a JSON copy of its numbers.
Its attacks are generic, Basic Melee Attack and Basic Ranged Attack: the
template each composes reads the weapon's die, proficiency and enhancement,
and the power's `damageCount` multiplies the die (ADR-012 §7's "2[W]"). A
ranged attack reads the weapon's `range` into a variable nothing checks a
target against; nothing tells a sword from a bow; an off-hand weapon is a
second property of fixed name; and a weapon with no die rolls `1d4`
(`execResolveWeaponDice`).

Borrowed: an ability reads the numbers of the item it is used with, its
bonus and its dice, and its damage is written in the ability as dice over
those numbers. Not borrowed: the copy on the token (principle 27: a use
names a reference, and the resolution reads that reference's entry); the
property's fixed name (principle 23: an ability names a place and a form the
ruleset declares, and one place holds several items, so a second weapon
needs no second name); the fallback die (2026-11-08: an entry lacking a key
an ability reads refuses the ruleset, VTT-1088); the unchecked range (under
OD-3 B a reach comes from the item and is checked at every use, VTT-1095);
one equipped weapon (each fitting reference is offered, D7). MapTool was not
read again for this report.

## Deviations

| Intended | What happened | Why |
|---|---|---|
| Task 2 builds `UseFault` beside `ItemFault` (D6) | `UseFault` was built in Task 6; Task 2 built `ItemFault` alone | `UseFault`'s first refusal is VTT-1103's, a Task 6 row; until Task 6 the gateway asked `rules.Offers` (`fd8393f`'s message) |
| The plan's constraint: every refusal a ruleset or a sheet meets today keeps its message and its place, but where D9 moves the spend rule | Refusals moved for input a ruleset can meet today: `@item.x` in an expression (was "unknown scope"); `"@item.x"` bound to an int param of an ability naming no item (was "must be an integer"); every unknown-scope error now ends "(valid scopes: caster, target, item)"; `@item.x` in `default_max_expr` or a threshold's `when`; `@item.x` in an expr binding of an ability naming no item, now refused at the spliced field after the composition's other checks; an expr binding no template splices that reads `@item.x` now loads; the reserved-word refusal's reason for `caster` and `target` ("would read caster as a scope") | `item` became a scope, so input that named it as anything else now names a scope; Task 2's review (S1) had them recorded rather than reverted, since QA's spliced case of VTT-1083 expects the spliced field, as an undeclared key in an expr binding is refused there today (`fd8393f`'s message) |
| The plan's constraint, again | The resources half of `SheetSpendFault` now reads "which no ability the sheet holds spends", where it read "names" | Task 7's review (S5, the controller's ruling): the words now match the references half and the schema; Task 7's second round asked that the report name it as a refusal changed outside D9 |
| Task 1's files and tests | `places_test.go`'s `TestTheFixtureKeepsItsPlaces` and `TestTheSchemaDescribesEveryPlaceField`, `qa_places_test.go`'s `TestQAPLTheSchemaDescribesPlaces` and `TestQAPLTheSchemasRequiredPlaceFieldsAreTheLoadersOwn`, and `qa_reference_fit_test.go`'s `TestQARF2CommittedFixturePlaces` changed | The valid fixture gained a place holding abilities and the schema's place became a `oneOf` of a place of entries and a place of abilities (D1); none is weaker, and a reviewer re-ran `fb7bc61`'s tests on the new code to see that only the schema's shape moved (`a390c1e`'s message) |
| R3's copies rule unchanged (D2) | Its refusal takes its noun from the place: in a place that holds abilities it says "ability", a place of entries keeping its words byte for byte; a new row, VTT-1155 | Task 1's review (S1): the words called an ability an entry; VTT-1038 keeps the entries' tests and stays true |
| Task 3: the smoke pass resolves through each entry (D18) | It also walks each branch outcome that reads the item, which the smoke roll may not take, through each entry, after the cost, within the 32-bit range (VTT-1156) | The implementer found that an entry unrollable only on an untaken branch passed; QA read VTT-1096 as reachable branches only, and the ruling (principle 25) checks every branch an entry could meet in play; the review then narrowed the walk to the outcomes that read the item, since the first walk read values no use sees |
| D11: a client sending `give_ability` or `take_ability` "is refused as an unknown command" | The frame no longer decodes, and the connection is closed as a malformed frame (`gateway: malformed frame`); no result comes back | Task 5's review (S6): only an old open tab against a new server could send one, since the bundle is embedded; through the MCP server it is an unknown tool (`a7d6350`'s message) |
| Task 5: `appendChange` kept for Task 9 | Deleted in Task 5 and written again in Task 9, which stamps every event of a batch | Nothing called it once give and take left, and lint refuses an unused function; the plan records the ruling (Task 5's "Deleted, not kept") |
| The plan's Task 5 and Task 7 lists | VTT-729 withdrawn in Task 5 for VTT-1145; VTT-789 and VTT-805 to VTT-808, which the list had missed, withdrawn for new Task 10 rows VTT-1157 to VTT-1161 | `add_actor`'s `abilityIds` sentence named `give_ability` and `take_ability`, and the console give's value-field rows went false with the give (`a7d6350`'s message) |
| The Ids bullet's successors for Task 7 | VTT-684 succeeded by VTT-1042, VTT-750 by VTT-1112 with VTT-1080, VTT-751 by VTT-1115 with VTT-1080; VTT-748 by nothing | Task 7's review (S1): each rule continues in those rows, as VTT-688's precedent; the Ids bullet named none |
| The plan's Task 11 list | VTT-1068 withdrawn for VTT-1164, and VTT-778 for VTT-1163 | VTT-1068 named "the correction's ability frames", false once no correction sends them (Task 11's review, M1); VTT-778's surviving half, with no ruleset served, needed a row of its own |
| R37: VTT-1142, an old log opens and the folds skip the old events | Withdrawn with its tests; no probe of an old log kept | The owner's ruling of 2026-11-28, no backward compatibility before release (`1cd4216`) |
| D15: a board click with an ability armed still sends nothing | A new row, VTT-1162: no `move_token` while the panel has armed an ability it offers, read as unarmed once it no longer offers the pair | Task 8's review (S3): no row held the rule, and Task 8 moved its guard from `abilityIds` to the armed offer |
| D10: an addition's refusals | VTT-1147 lists, second, a reference id the sheet holds, which the fold refuses ahead of the copies and resource rules | Task 9's review (M1): the row as first worded was false for a held reference id |
| D16: the console's group | tavern-brawl, with no catalogue and only `moves`, now gets an addition; an accepted addition clears both value fields whether or not they fed it | The chooser offers abilities for such a place (VTT-1140); the clearing follows the console's give at `a1d29a0`, as SPEC-022 states (Task 10's review, S1) |
| Task 6 and Task 12: the 5b content pin | `qa_shipped_references_test.go`'s D21 checks read a reference in a place of abilities against the ruleset's abilities, and its pickers skip such a reference; its digest re-derived by hand in Tasks 6 and 12 | The owner has not answered whether that pin stands (under "What could not be established"); the commit hook found a picker drawing an ability's reference by map order (`476cce7`'s message) |
| Task 11: `client/e2e/conditions.spec.ts` in Task 12 | Its striker gained its `powers` reference in Task 11 | Task 11's review (M3): the spec had failed since Task 6, its actor holding its ability by no reference |
| Task 12's condition: `git grep -n -E '"prof": [0-9]|1d[0-9]+ *\+'` prints nothing | It prints `rally.json`'s recovery, `1d6 + @target.con`, which D14 keeps, and it would miss a string bound as `"prof": "3"` | The search was written against the old binding, a number; `prof` is an `expr` param now (D14), so a bound literal is a string. Item 8 states what the search prints (Task 12's review, N1) |
| Task 12: the goldens | Compiled powers dumped by `DumpCompiledPower`, the use goldens and adventure-night's `state.json` written by hand from the content, the archer's line by the controller on the owner's word, the stream re-recorded | `state.json`'s README has it written by hand; the reviewer found each line from the adventure's own files and none from the stream (`b752178`'s message) |
| Task 13: a gate run on the ledger commit | A run stopped and a run red on `d098ae8`, then `e71889b` and a run green on it | Item 9 |

## The existing tests that changed

Each task's commit lists its own; `git show --stat <commit>` names every file.
- **The fixtures:** `internal/rules/testdata/valid` gains `november`, a
  place of abilities (Task 1), and
  `internal/rules/conformance/testdata/minimal-v2-item` is new (Task 3).
- **Calls whose signature moved:** `EvalScoped` takes the item's values
  (`expr_test.go`, `compile_test.go`); the reserved-word cases and
  `internal/rules/testdata/invalid-v2/reserved-scope-word-condition` read
  the new words (Task 2).
- **The read surface:** `places_route_test.go`'s expected places;
  `qa_places_route_test.go`'s field list, its test renamed
  `TestQAPREachPlaceCarriesExactlyItsFields`, and its committed fixture's
  place of abilities; the client fixtures building a `PlaceDef` gain
  `abilities: false` (Task 4).
- **Give and take:** a test that gave or took only to change a sheet
  appended `AbilityGiven` or `AbilityTaken` itself until Task 11; the test
  files whose whole subject was give and take are deleted, toy-brawl loses
  its give and take steps, and its golden is re-derived and re-recorded
  (Task 5).
- **The switch:** the Go tests that used an ability their actor named hold
  it by reference; the tests that used tavern-brawl as a ruleset with no
  places moved to `testdata/valid-v2`; ported QA tests renamed (Task 6).
- **Where a sheet enters:** `TestAnActorFilesSpendRuleIsReadBeforeItsReferences`
  became `TestAnActorFilesSpendRuleIsReadAfterItsReferences`, D9 inverting
  it; `qa_sheet_ability_test.go`, `actor_empty_ability_test.go`,
  `qa_actor_empty_ability_test.go`, `empty_abilities_test.go`,
  `TestQADataConformancePinsAbilityIDs` and
  `TestQADataScenarioGoldensCarryAbilityIDs` are deleted with the list they
  tested; the guide statblock test became
  `TestQADataGuideStatblocksHoldAbilitiesByReference` (Task 7).
- **The panel:** the client tests that offered by `abilityIds` read
  references; `qa-reference-panel.test.ts`'s no-ruleset case now expects
  `november` drawn by its key and no Abilities section; the give and take
  of the sheet-news tests are modelled as reference events; ported names
  say "holds" for "names" (Task 8).
- **Adding and removing:** `watchable_abilities_test.go`'s log names the
  served ruleset at its setup, and `viewpoint_test.go`'s `envelope` gains a
  `RulesetNamed` arm (Task 9).
- **The old list:** the tests whose subject it was are deleted, among them
  `internal/campaign/ability_reopen_test.go` and
  `qa_ability_reopen_test.go`, `internal/engine/ability_change_test.go`,
  `internal/perceive/ability_correction_test.go` and the contract's ability
  fixtures; `internal/perceive/ability_internal_test.go`'s helpers moved to
  `sheet_log_internal_test.go` (Task 11).
- **The content:** `qa_ruleset_route_test.go`'s `qaRRCheckAbilities`
  accepts `rangeFrom`; the e2e specs press "Longsword Strike — Longsword"
  and use it through its reference (Task 12).
- **Unchanged:** `tools/mutation-equivalents.txt`; `internal/harness/engine.go`
  but `isBatchCommand`.

## Phase 4a adjudications

QA was blind to the source in each task that had it. Phase 4a did not run
for Task 0, which is prose, for Tasks 5 and 11, which are deletions, for
`d098ae8`, the comment ledger, or for `e71889b`, a test case alone. The
ledger was read by the controller, who checked by script that no row is
raised and that each row dropped is a deleted file's and each row added a
new file's. Each finding, then its adjudication:
- Task 1 (`internal/rules/qa_ability_places_test.go`): no defect.
  - G1: `abilities: false` is a place of entries — SPEC-028 to state it.
  - G2: the words for an unheld ability — SPEC-028 to state them.
  - G3: the copies rule's words call an ability an entry — to the reviewer;
    fixed, VTT-1155.
  - G4: the words of a state's bound — the specification.
  - G5: the order, abilities before the form keys, and VTT-1078 against the
    sheet's other refusals — the specification.
  - G6: `forms: []` admitted on a place of abilities — the specification;
    `TestQAAPAPlaceHoldingAbilitiesWithAnEmptyOrNullFormsLoads` holds it.
  - G7: `AbilitiesOf` of an id the ruleset lacks, or of nil — the
    specification.
  - G8: the client — the later tasks.
  - QA disclosed that a search of its own printed import lines of
    `sheet.go` and `resolve.go` and `schema.go`'s embed line — recorded.
- Task 2 (`internal/rules/qa_ability_item_test.go`,
  `tools/toolgen/qa_use_ability_reference_test.go`): no defect; QA found a
  degenerate fixture of its own, a vs reading a key both entries held equal,
  and fixed it.
  - VTT-1091's Go QA test sits in `internal/rules`, since
    `.go-arch-lint.yml` excludes the contract's test files by name — no
    change.
  - VTT-1091's TypeScript half untested by QA — `contract/events.test.ts`
    holds it.
  - Which field or entry is named when several fault — no change.
  - A reference whose entry the catalogue lacks is answered "is not of
    form" — near-theoretical, since a sheet enters fitting — no code.
  - VTT-630's words name `@caster` and `@target` only — the single-actor
    words for `@item` were added at the review (S2).
  - `use_ability`'s `targetIds` text, "within the ability's range" — Task 6
    (VTT-1108).
  - `UseFault` absent — Task 6 (the deviations).
- Task 3 (`internal/rules/conformance/qa_item_conformance_test.go`):
  - A specification ambiguity, which QA's failing test showed: VTT-1096's
    "a use cannot be evaluated", read as reachable branches only — ruled
    that every branch's outcomes are checked through every entry (principle
    25), a new row VTT-1156; QA's test renamed
    `TestQAICABadValueOnABranchNoRollTakesFails` and turned to the ruling.
  - Several bad entries: the first in byte order — tested by the
    implementer, and VTT-1096 reworded.
  - A golden's references are not checked against the ruleset — test
    fixtures — no code.
  - The dump's item shape and an always effect's reason text — the
    specification.
  - A golden per declared ability is required while the package doc said
    "if any" — the doc fixed at the review (S3).
  - The golden roller hands an expression's results to its first dice node,
    so the dice of an expression cannot be pinned apart — wrong: the
    reviewer pinned `1d20 + 1d4` with a step per dice term, and the carry to
    Task 12 was dropped (S6).
- Task 4 (`internal/gateway/qa_ability_item_route_test.go`,
  `internal/mcp/qa_ruleset_item_description_test.go`): no defect; QA
  tightened a loose predicate of its own.
  - VTT-1099's "each place's `abilities`" is true or false on every place —
    what the code does — no change.
  - VTT-1101 is held for its words alone — no change.
  - Maximum targets has no row — D21 keeps it the power's — no row.
  - A declared sheet need not show a place of abilities — VTT-1079's; the
    specification to state it.
- Task 6 (`internal/gateway/qa_use_by_reference_test.go`,
  `internal/mcp/qa_get_ruleset_player_read_test.go`): no defect.
  - An id the ruleset lacks, or a repeated ability, in a place of abilities —
    reachable only by an addition with no ruleset served, refused at `vtt
    serve` — near-theoretical — no code.
  - The unheld refusal's words are the same for an item ability and one
    naming none — no change.
  - "While the campaign is not poisoned" — VTT-1105's clause — no change.
- Task 7 (`internal/rules/qa_spend_by_reference_test.go`,
  `internal/gateway/qa_add_actor_spend_by_reference_test.go`,
  `internal/adventure/qa_actor_spend_by_reference_test.go`; `vtt serve
  --ruleset` driven as a process, which named every misfit actor with its
  first fault in byte order and served the fitting campaign): no failure.
  QA ran `git add -N` by mistake and undid it; the tree's hash was
  unchanged.
  - G1: D9's "answers with field `references` … then the first resource" is
    shorthand; the rows name the field, and the resources half answers
    `resources` — the plan is frozen — no change.
  - G2: the references half's reason is in no row or specification —
    SPEC-025.
  - G3: VTT-1117 states no order between its halves, D9 does, and QA pinned
    it — no change.
  - G4: `vtt serve` reads no `ability_ids` — SPEC-025.
  - G5: an entry may not share an ability's id, so the degenerate case
    cannot be built — none.
  - G6: `abilityIds`'s doc said "with or without one" — to the review;
    reworded "with a ruleset served or none" (S3), and the field left the
    schema in Task 11.
  - G7: "names" in the refusals' words — to the review; the resources half
    reworded (S5, the deviations), VTT-690's kept.
  - G8: the MCP's refusal of a null current is not the gateway's — an
    earlier ticket's check — out of scope.
  - Needing an id: none new; the file holding `ability_ids` and `Compile`
    were refused at the sort, a mistyped id is VTT-1080's with VTT-1112's
    order, and `SheetSpendFault`'s own contract is held by VTT-1114's,
    VTT-1117's and VTT-1118's tests.
- Task 8 (`client/test/qa-panel-by-reference.test.ts`): no failure; an
  injection first green on an unreachable state was redone on a reachable
  one.
  - G1: an armed pair that no longer fits — a board click moves, as
    intended — SPEC-022's sentence to be restated.
  - G2: an entry with no value for `rangeFrom`'s key draws no target — D21
    refuses such an entry at load, so only a window behind its server meets
    it — near-theoretical — none.
  - G3: a reference to an entry the window's catalogue lacks is not offered
    — refused at addition with a ruleset served — none.
  - G4: VTT-1124's value order against SPEC-022 for a key held as both types
    — older than this ticket, and `add_actor` refuses the wrong type — none.
  - G5: "by reference id" is byte order — none.
  - G6: the em dash's spacing — D15's form asserted — none.
  - G7: the chips' order for the DM and the agent — older than this ticket —
    none.
  - G8: the acting token targeted at distance 0 — older (VTT-439's "your
    own included") — none.
  - Needing an id: D15's board click with an ability armed — VTT-1162, at
    the review.
- Task 9 (`internal/gateway/qa_reference_resource_test.go`,
  `internal/mcp/qa_add_reference_current_test.go`): no failure.
  - G1: when several keys are unspent, the first in byte order is named —
    no row.
  - G2: VTT-1147's later cases for an actor the campaign lacks — the fold
    refuses, as its last clause says — none.
  - G3: a carried key the sheet holds and the ability spends is that
    ability's resource, so the held-resource and lacking-resource cases
    cannot both hold — none.
  - G4: a removal of a reference in a place of abilities naming an id the
    ruleset lacks — unreachable with a ruleset served (VTT-1044 at `vtt
    serve`, VTT-1112 at `add_actor`) — near-theoretical — none.
  - G5: the no-ruleset wording for an entry — to the review; kept (N2),
    since without a ruleset the gateway cannot tell an entry from an
    ability.
  - G6: the role string — none.
  - G7: SPEC-028's and SPEC-026's sentences — the specification.
  - G8: the descriptions — none.
- Task 10 (`client/test/qa-console-ability.test.ts`): no failure; an
  injection, a current of `""`, was degenerate.
  - Hidden value fields kept after an accepted addition — to the review;
    ruled that both clear (the deviations).
  - A reference to an ability is labelled by the ability's name — SPEC-022.
  - The list's order and names; a first option "choose an ability";
    entries before a place is chosen; trimming and "+7" accepted as the
    give did; the current's notice alone when both values are invalid — no
    change, and no new id.
- Task 12 (`internal/rules/qa_shipped_items_test.go`): no failure; each
  attack resolved through invented entries of its form with distinct
  values, its bonus, dice and reach following the entry.
  - "Attacks with a weapon" is not defined, read as "has a resolution" — no
    row changed.
  - What VTT-1144 counts as enough for a guide to say — no row changed.
  - `get_ruleset`'s item claim is VTT-1098's, the route's.
  - SPEC-024's, SPEC-027's and SPEC-028's sentences gone stale — the
    specification task.
  - Needing an id: D14's content is a preference, held by the conformance
    goldens and the QASI tests — none new.

## The reading reviews

Each task had a reviewer who wrote none of it; each Must and Should was
fixed in the task's commit unless the entry says where it went.
- Task 0: the verifier, who did not write the ticket (passes, with gaps G1
  to G15), then a reading review. The first round: rows false against
  `SheetSpendFault`, the panel's target button, offers of abilities a sheet
  does not hold, VTT-439 under D21, whole rows withdrawn for their
  ability-id clause; successors missing for a give's order, its stamps and
  its sequence; D21's edges; sentences of the ticket; the mapping. The
  second round: VTT-1093's refusal read against D14's own binding, the
  order-of-refusals constraint, the range field's type across Tasks 4 and
  8, and the table's cells.
- Task 1: M1, a QA comment pointing at the plan; S1, the copies words
  (VTT-1155); S2, VTT-1076 and VTT-1081 reworded; S3, QA's tests in no
  cell; S4, the contract's `Reference` docs; S5, `/api/ruleset` serving
  `forms` as null for a place of abilities, carried to Task 4; nits.
- Task 2: the first round: M1, `atom.schema.json` calling a range a
  compile-time constant; S1, the refusals that moved (the deviations); S2,
  the single-actor advice steering to a sheet key; S3, false comments; S5,
  QA's tests in no cell. The second round: no Must or Should; QA's comments
  pointing at the plan became row ids; the property-key reason changed for
  `caster` and `target` too, recorded; `Eval`'s advice to write a bare
  reference, for an item reference the loader refuses first — no code
  (2026-10-21). `expr.go`'s grammar block, `Resolve`'s validation order
  and `compile.go`'s matrix line become pointers at the specification task.
- Task 3: the first round: S1, the walk read values no use sees (it failed
  where a use passed, passed where one failed, and blamed an innocent
  entry), narrowed; S2, pointers to the wrong row; S3, docs saying "(if
  any)" and "from the manifest"; S4, VTT-1156's and VTT-1096's words; S5, a
  weak byte-order test; S6, the rolls sentence. The second round: a case
  failing after the cost; VTT-1156 scoped to a branch the smoke pass's own
  use does not take; a measurement in a comment.
- Task 4: no Must. S1, VTT-1098's cited test could not tell the items
  apart, QA's now cited; S2, the description's copies clause for a place
  of abilities; a client pointer. A comment in `client/src/view/player.ts`
  that an item's range made false, carried to Task 8.
- Task 5: no Must. S1, the reserved line's reason; S2, a debt paragraph;
  S3, checks of the shortened sentence left with no row, deleted; S4, dead
  scaffolding in a QA test; S5, the plan not recording the rulings; S6,
  D11's stated cost (the deviations); a dead CSS selector.
- Task 6: M1, a guide sentence the switch made false; S1, `add_actor`'s
  `abilityIds` doc; S3, QA's tests in no cell; S4, the digest's comment; a
  test case that did not show what it named; a comment's reason; a rewrap;
  give and take wording in ported tests. S2 recorded the windows until
  Tasks 8 and 10 (under "What could not be established"). The reviewer
  drove goblin-ambush through `vtt serve`: after a `remove_reference` of
  `rally` its use was refused though `ability_ids` named it, and an
  `add_reference` of it let the cutter use it.
- Task 7: the first round, no Must: S1, successors for withdrawn rows that named
  none (the deviations); S2, a withdrawn id cited; S3, the `abilityIds`
  sentence's antecedent; S4, the window until Task 8; S5, the resources
  reason's word; pointers, QA's cells, a subtest title, VTT-1119's words.
  The second round: no Must or Should; the report to name S5's ruling (the
  deviations). An implementer's break script emptied
  `tools/toolgen/main.go`; it was rebuilt from the commit and its edits,
  and the reviewer found its diff the intended lines and the generated
  copies of `tools.json` equal to `go run ./tools/toolgen`.
- Task 8: the first round, no Must: S1 and S2, mutation-equivalent reasons; S3,
  the board-click tests cited under a target press's row (VTT-1162); S4,
  QA's cells; ported names still saying a sheet names; `armedOffer` moved
  from the view into `player.ts`; a specification quoting a renamed test.
  The reviewer saw tavern-brawl's default page draw no `moves` section once
  `/api/ruleset` answered, and an armed pair whose reference was removed
  draw no target and let a click move.
- Task 9: the first round: M1, VTT-1147 false for a held reference id; S1, a
  comment contradicting its neighbour; S2 and S3, QA's tests in no cell;
  S4, a set's order before a batch opening with a `RulesetNamed` untested;
  N6, the place-holds-abilities reading copied, now `AbilitiesOf`'s. A
  second round followed (`72b8449`'s message).
- Task 10: the first round, no Must: S1, hidden value fields kept after an
  accepted addition (the deviations); S2, restored tests in no cell of the
  rows they hold; the notice's word; a citation outside its row. S3 and N2
  went to the owner as layout questions (under "What could not be
  established").
- Task 11: M1, VTT-1068 naming ability frames (the deviations); M2,
  withdrawal reasons claiming that both folds skip an old event, false for
  `engine.Apply` and restating the withdrawn VTT-1142, now ending at "once
  the contract holds no …"; M3, the conditions e2e spec; S1, the plan
  behind the ruling of 2026-11-28; a break naming no check.
- Task 12: the first round, no Must: S1, the VTT-1143 check blind to an
  attack reading the wrong key; S2, a guide sentence measuring range
  between targets; a reference called the weapon; ragged wraps; the plan's
  search (the deviations). The second round left a nit: the attack check
  compares roles per form, and QA's tests hold the case across forms.
- Task 13 (`e71889b`): a case name made explicit. The reviewer read
  `INVERT_NEGATIVES` and `ARITHMETIC_BASE` as the same mutant in the
  gremlins release the gate runs.

## The plan's gaps

- **G1.** Rule 9, completed; see "Rule 9".
- **G2.** The files reached are the ticket's list and G2's, and also:
  `adventures/goblin-ambush/guide.md` (Task 12, Hunter's Flurry's reach);
  `client/src/style.css` (Task 5, a selector of the console's give);
  `internal/adventure/format.go` (Task 7, `AdventureActor` loses
  `AbilityIDs`); `internal/gateway/seat.go` (Task 6, the seat holds the
  served ruleset for `watchable`); `internal/rules/schema/atom.schema.json`
  (Task 2's review); `docs/verification-debt.md` (Task 5);
  `docs/specifications/022-a-client-holds-one-log.md` (Task 8, a renamed
  test's title); `tools/ts-mutation-equivalents.txt` (Tasks 5, 8 and 10);
  and the tests above. `internal/harness/engine.go` changes in
  `isBatchCommand` alone, as G2 said.
- **G3.** D7: a player's `/api/ruleset` answers what their sheets hold, item
  or none (VTT-1105); the use and the panel follow the items.
- **G4.** OD-3 B, D21: the crossbow's range stands only in its entry, and
  Crossbow Shot binds its distance to `@item.range` (VTT-1093 to VTT-1095,
  VTT-1100, VTT-1125).
- **G5.** D5: VTT-1087 and VTT-1088 refuse both at load.
- **G6.** D10: `AddReference.resources`, and a removal's batch (VTT-1126 to
  VTT-1135, VTT-1147, VTT-1148).
- **G7.** Principle 5, named to the owner at sign-off: broken for give and
  take by the ruling of 2026-11-27 (D11, `a7d6350`), and for what the old
  events said by OD-2 A (`1cd4216`).
- **G8.** The alpha campaign gave its characters their abilities through
  `AbilityGiven` (the plan's P2). By the ruling of 2026-11-28 nothing
  reads or skips old data as a rule, and VTT-1142 is withdrawn. Task 11's
  implementer had opened a scratch copy of that log before the ruling
  arrived; nothing of that probe is committed, and no rule rests on it.
- **G9.** D3: VTT-1078 and VTT-1079.
- **G10.** D9: VTT-1111 to VTT-1118, with the rows they succeed.
- **G11.** Holds from `1cd4216`: the contract has no `ability_ids`
  (VTT-1141).
- **G12.** `use_ability` does not require `referenceId` (VTT-1092), nor
  `add_reference` `resources` (VTT-1138).
- **G13.** D14: `melee_weapon` and `ranged_weapon`.
- **G14.** D17: `AbilityUsed` is unchanged; which item a use went through is
  step 1 item 7's.
- **G15.** Does not hold. SPEC-015 states that each controlled party member
  of the watchable set "carries a copy of the ability ids its sheet names"
  and that a set changes "as at a give or a take", citing VTT-731, which
  Task 6 withdrew for VTT-1106; it did so at `bf67d34` too. The plan's
  check 6 searched for `ability_ids`, which SPEC-015 writes as "ability
  ids". Writing this report surfaced it; SPEC-015 moves with the
  specification task.

## What the next full mutation run should find

The client code this ticket adds or changes: `client/src/player.ts`'s
`offersFor`, `armedOffer`, `holdsAbilities`, `reachOf`, `targetableTokens`'
reach and the default page's skip of a place of abilities;
`client/src/view/player.ts`'s offers and the armed pair;
`client/src/view/dm.ts`'s Catalogue chooser of abilities and its value
fields; `client/src/commands.ts`'s `useAbility` and `addReference`;
`client/src/app.ts`'s click paths; and what left `client/src/fold.ts`,
`client/src/view/feed.ts` and `client/src/view/spectator.ts` with the old
list. What `task check` judged of the stored report is under item 9; a full
run is the owner's to ask for (SPEC-023).

`tools/ts-mutation-equivalents.txt` was edited only where the code an entry
names changed or left: the console give's and take's entries left with
them (`a7d6350`), the panel's reasons were written again for `offersFor`
and `armedOffer` (`e0e62d2`), and the namer's reason names the console's
new reads (`ad9926f`). No entry was added, and no survivor is answered ahead
of a run that names it.

On the Go side, `internal/rules`, `internal/rules/conformance`,
`internal/gateway`, `internal/engine`, `internal/perceive`,
`internal/adventure`, `internal/adventure/conformance`, `internal/mcp` and
`internal/campaign` are in the mutation gate's packages; `internal/eventgen`,
`internal/harness`, `cmd/vtt` and `tools/toolgen` are not.
`tools/mutation-equivalents.txt` is not edited; the gate's verdict on
`e71889b` is under item 9.

## What could not be established

- **Decided without the owner, to put to him** (each the controller's
  ruling at the task named):
  - OD-3 read as B (Task 0): the owner's answer was read as B and he was
    told so; he has not confirmed that reading, only not objected to it.
    D21 stands on it, and with it Tasks 2, 3, 4, 8 and 12.
  - `UseFault` moved from Task 2 to Task 6 (the deviations).
  - Every branch an entry could meet in play is walked (Task 3, VTT-1156),
    then narrowed at the review.
  - VTT-729, and the console rows VTT-789 and VTT-805 to VTT-808, withdrawn
    in Task 5, with VTT-1157 to VTT-1161 allocated; `appendChange` deleted
    and written again; dnd45e-minimal's guide losing its give and take
    clause (Task 5).
  - VTT-690's words kept for `UseFault`'s first refusal, and `ItemFault`'s
    `rules: resolve:` prefix kept beside its `gateway: use_ability:` (Task
    6), so a use refused at the gateway may answer under either prefix.
  - VTT-684, VTT-750 and VTT-751's successors, and the resources half's word
    (Task 7).
  - VTT-1162 (Task 8); VTT-1147 reworded (Task 9); an accepted addition
    clearing both value fields (Task 10); VTT-1163 and VTT-1164 (Task 11).
- **The console's layout, put to the owner at Task 10's review:** the
  Catalogue row draws the entry or ability chooser before the place it
  depends on (5b's order: on tavern-brawl the first chooser is empty until
  `moves` is chosen); and once a value is typed the placeholder naming its
  resource is hidden, so a choice switched from a limited ability to
  another keeps the values with nothing visible naming the new resource.
  Both are unanswered, and the code is as 5b and `a1d29a0` left it.
- **The 5b content pin.** `TestQASRTheContentIsD21sAsWritten` holds the
  shipped places and references against a digest derived by hand; it was
  derived again in Task 6 and in Task 12. Whether that pin stands was put to
  the owner with 5b's report, and he has not said.
- **The client's stored mutation report** is out of date (SPEC-023): it
  measured `d1ff728`. When the full run happens is the owner's.
- **`use_ability`'s refusal still says "does not name ability"** (VTT-690's
  words, kept by Task 6's ruling and again at Task 11). With the list gone,
  a reference names an ability, so the words are plain; whether the owner
  wants "does not hold" is not asked.
- **Failures seen once and not isolated.**
  `internal/gateway/qa_reannounce_test.go#TestQARADMRevocationIsAnnouncedToEveryRoleAndBothTargetConnections`
  failed during Task 11 on "TempDir RemoveAll cleanup: directory not empty"
  and passed on re-runs; the reviewer's reading, unverified, is that
  `httptest.Server.Close` does not wait for hijacked websocket handlers, so a
  late SQLite transaction could write a journal after `RemoveAll` listed the
  directory. `client/test/metadata.test.ts`'s "a refused roster REJECTS
  rather than answering with an empty table" failed during Task 12 under
  parallel Go load. Both pass in `task check` on `e71889b`; if either
  recurs it gets a debt entry or a fix of its own.
- **The windows on the branch**, each closed by a later commit of the
  branch, which is not merged, so none could reach a table:
  - From `a390c1e` to `a1d29a0`, `/api/ruleset` served `forms` as null for a
    place of abilities; only the fixture `internal/rules/testdata/valid`
    declared one.
  - From `476cce7` to `e0e62d2` and `ad9926f`, the panel offered by
    `abilityIds`, so after a removal of an ability's reference it offered a
    button the server refused; tavern-brawl's default page drew `moves` as
    a place section; the console listed ability references as entries.
  - From `adfaf92` to `e0e62d2`, the panel offered no shipped actor any
    ability, and `client/e2e/table.spec.ts`'s "a player's ability reaches
    the creature they aim it at" was red.
  - From `476cce7` to `1cd4216`, `client/e2e/conditions.spec.ts` was red,
    its striker holding its ability by no reference.
  - `72b8449` regenerated `contract/gen/ts/vtt/v1/commands_pb.ts` for
    `AddReference.resources` and did not rebuild `cmd/vtt/webdist`. A
    rebuild at `72b8449` (`bunx vite build --config client/vite.config.ts`
    in a copy made with `git archive`) differs from the committed bundle in
    `assets/index.js`, so `check:drift` would have refused that commit; at
    `e0e62d2`, the commit before it, the same rebuild is byte for byte the
    committed bundle. `check:drift` runs in `task check` and at pre-push
    (`.lefthook.yml`), and the branch has not been pushed. `ad9926f` rebuilt
    the bundle; the console sent no resources before `ad9926f`.
  - From `adfaf92` to `e0e62d2`, a sheet given `abilityIds` by the agent
    still drew an ability button that the server refused (Task 7's review,
    S4).
- **Found while writing this report:**
  - G15 is false (under "The plan's gaps"): SPEC-015 moves.
  - `internal/rules/schema/ruleset.schema.json`'s description of a property
    key says it "must not be "caster" or "target"", and leaves out `item`,
    which `rules.Load` also refuses since `fd8393f` (VTT-1085). No review
    named it. It is recorded in `docs/verification-debt.md`
    ("`ruleset.schema.json` does not name `item` …") and left for a ticket
    of its own.
  - No row names the time an `add_reference`'s, a `change_reference`'s or a
    `remove_reference`'s batch carries. `docs/verification-debt.md`'s entry
    "Nothing checks the time a give's or a take's batch carries" closed with
    give and take and says the gap returns with Task 9's stamp and that its
    rows should name the time; VTT-1149 names the issuer alone, and
    `reference_resource_internal_test.go`'s `issueBatch` checks that each
    event carries a time, not which time a batch carries. The entry now says
    it was reopened by `72b8449`, with a recipe checked on `e71889b`: with
    it applied, `go test ./internal/gateway/ ./cmd/vtt/` stays green.
- **The specifications at `e71889b`** still cite withdrawn rows: SPEC-007,
  SPEC-012, SPEC-013, SPEC-015, SPEC-016, SPEC-018, SPEC-021, SPEC-022,
  SPEC-024, SPEC-025, SPEC-026 and SPEC-028. Sentences gone false, among
  others: SPEC-024's `"version": "1"`; SPEC-027's "No ability reads an
  entry"; SPEC-028's place of the form `weapon` and "No ability reads a
  reference"; SPEC-028's "A `remove_reference` goes through `ToEvent` and
  `campaign.Append` alone"; SPEC-026's `handleTakeAbility`; SPEC-007's "with
  or without one (VTT-749)" and its citations of the deleted
  `TestAddActorSaysAnActorUsesOnlyTheAbilitiesItNames` and
  `TestUseAbilitySaysAUseTheSheetDoesNotNameIsRefused`; SPEC-012's citation
  of `TestAPlayersReadFollowsAGiveAndATake`; SPEC-025's "which no ability
  the sheet names spends"; and D11's stated cost wherever SPEC-007 and
  SPEC-013 repeat it. Code comments that become pointers when the
  specifications take their content: `internal/rules/expr.go`'s grammar
  block (`scope := 'caster' | 'target'`), `Resolve`'s validation order
  ("declared range"), `compile.go`'s composition matrix ("Targeting is a
  compile-time constant") and `ruleset.schema.json`'s pointer to the
  grammar. All resolve with the specification task.
- **The alpha campaign.** The controller's record says no task touched
  `~/dev/vtt-alpha`, outside the repository; this report cannot check it.
  Under OD-2 A its characters start with no abilities until the DM adds
  them; when it is served from a tree holding this change is the owner's.
- **The plan's Task 12 search is wrong as worded** (the deviations): it
  prints `rally.json`, which D14 keeps, and misses a bound string such as
  `"prof": "3"`. The plan is not rewritten; item 8 states what the searches
  print.
- **MapTool was not read again for this report.** "Rule 9" rests on the
  plan's P7 at RPTool `63862e4`.

## What was deliberately left out

- **The ticket's "Not this ticket":** an item offering an action of its own,
  ADR-012 §3's other direction; procedures, and an ability that uses two
  items at once (step 2); actions reached through sets, slots or conditions;
  equipping as an action with a cost (step 2, ADR-012 §9); derived
  properties (step 1 item 6).
- **By the owner's rulings:** telling a player of an item (2026-11-25);
  keeping a campaign's old abilities (OD-2 A); any test, probe or skip of an
  old log, and a polite refusal of a removed command (2026-11-28); a
  migration (2026-09-04); new gate work (2026-08-27).
- **Unchanged (D17, D19):** `AbilityUsed`; targeting's maximum targets,
  which stays the power's; `internal/harness` but `isBatchCommand`; every
  `RulesetNamed` writer but the removal's; `WatchableActor`'s field; no
  absence gate for the deleted commands, the descriptor tests passing by
  deletion.
- **Near-theoretical, with no code, test or debt entry (the ruling of
  2026-10-21):** a reference whose entry the catalogue lacks answered "is
  not of form"; Task 3's walk reading the opening values less the cost
  where `Resolve` also reads earlier outcomes of the same branch, so an
  item outcome dividing by a resource an earlier outcome changed could be
  reported where `Resolve` passes; an id the ruleset lacks, or a repeated
  ability, in a place of abilities; a panel's entry with no value for
  `rangeFrom`'s key; a removal of a reference naming an id the ruleset
  lacks; `Eval`'s advice for an item reference; and the plan's "Known, and
  not findings": additions of the same ability to a place holding it once,
  each judged before the other lands; a recorded roll showing
  `@item.<key>`; an item ability whose form a sheet never holds being never
  offered.
- **Known, and kept:** `"abilities": null` on a place and `"item": null` on
  an ability load as absent, while the schemas, a boolean and an object,
  refuse `null`; the loader reads absent and `null` alike (SPEC-024), as
  for `copies` (Tasks 1 and 2, noted by their implementers).
  `client/src/commands.ts`'s `addReference` doc speaks of an entry and not
  of `resources`: the file stood above its comment ceiling, so its sentence
  was left as it was (Task 10).
- **The client's full mutation run**, the owner's to ask for.
- **The specifications** (D20, and SPEC-015 with them), in the
  specification task that follows this report (the plan's Task 14), each
  changed sentence re-run by someone other than its writer.
