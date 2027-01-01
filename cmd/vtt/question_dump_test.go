package main

import (
	"os"
	"testing"
)

// Keep client/test/fold-question.test.ts on the same fixtures.
func TestTheDumpOfAnOpenQuestionIsTheCommittedOne(t *testing.T) {
	got := foldedDump(t, readEnvelopes(t, "../../contract/testdata/question_log.json"))
	want, err := os.ReadFile("../../contract/testdata/question_dump.json")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("dump:\n%s\nwant:\n%s", got, want)
	}
}
