#!/usr/bin/env python3
"""Boundary tests for check-mutation.py.

This script is a gate, and the standing lesson from the coverage gate's five
review rounds is that gates ship with "passes when it should fail" holes. The
tests below inject a fake gremlins runner, so they assert on EXIT CODES and
which mutants are reported — the boundary — without running real mutation
testing (which takes ~111s).

Run: python3 tools/check_mutation_test.py
"""

import contextlib
import importlib.util
import io
import json
import os
import re
import shutil
import subprocess
import tempfile
import unittest

_spec = importlib.util.spec_from_file_location(
    "check_mutation", os.path.join(os.path.dirname(os.path.abspath(__file__)), "check-mutation.py"))
cm = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(cm)

def gremlins_output(*survivors, killed=9, timed_out=0, timed_out_locs=(), not_covered=0,
                    killed_locs=(), skipped=()):
    """Fake a gremlins run: survivors are (mutator, location) pairs.

    THE LINES AND THE SUMMARY AGREE BY CONSTRUCTION, because real gremlins
    output does. Measured 2026-08-10 on internal/rules: 553 per-mutant lines
    against a summary of 498 killed + 16 lived + 38 not covered + 1 timed out,
    and NOT COVERED does get a line of its own.

    This used to emit ONE `KILLED` line beside a summary claiming nine, which
    is output gremlins cannot produce. A fixture that models impossible output
    is a lie of its own, and this one hid the tally check — the cheapest
    available cross-check on a run that silently lost 88 mutants to a full disk.
    """
    lines = [f"      KILLED CONDITIONALS_NEGATION at k{i}.go:1:1" for i in range(killed)]
    lines += [f"      KILLED {m} at {loc}" for m, loc in killed_locs]
    lines += [f"     SKIPPED {m} at {loc}" for m, loc in skipped]
    lines += [f"       LIVED {m} at {loc}" for m, loc in survivors]
    lines += [f"  NOT COVERED CONDITIONALS_NEGATION at n{i}.go:1:1" for i in range(not_covered)]
    # Named locations when given, otherwise as many anonymous ones as the
    # summary claims — either way the two halves match.
    locs = list(timed_out_locs) or [("CONDITIONALS_NEGATION", f"t{i}.go:1:1") for i in range(timed_out)]
    lines += [f"   TIMED OUT {m} at {loc}" for m, loc in locs]
    return "\n".join(lines) + (
        f"\nMutation testing completed in 1 seconds\n"
        f"Killed: {killed + len(killed_locs)}, Lived: {len(survivors)}, "
        f"Not covered: {not_covered}\n"
        f"Timed out: {len(locs)}, Not viable: 0, Skipped: {len(skipped)}\n"
        f"Test efficacy: 100.00%\n")


def runner_for(mapping):
    """A fake runner returning canned output per package."""
    return lambda pkg: mapping.get(pkg, gremlins_output())


def equivalents(test, text):
    fh = tempfile.NamedTemporaryFile("w", suffix=".txt", delete=False)
    test.addCleanup(os.remove, fh.name)
    fh.write(text)
    fh.close()
    return fh.name


# The source every equivalents fixture below names.
#
# It has to be REAL source at REAL columns: the gate reads each survivor's code
# from the tree at the position gremlins reports, and checks each entry's code
# against the file it names.
#
# COLUMNS ARE 1-BASED BYTE OFFSETS and the operator has to land on the one the
# survivor names, which is why these read `if a<b {` rather than the gofmt-ed
# `if a < b {`.
#
# The lines are DELIBERATELY DISTINCT where the tests rely on two survivors
# sitting on different code (10 vs 11 vs 14), and DELIBERATELY IDENTICAL where
# they rely on one code standing several times in a file (30/40/50/60).
GO_LINES = {
    10: "if a<b {",            # col 5 is `<`   -- the canonical adjudication
    11: "if c>d {",            # col 5 is `>`   -- one line away, DIFFERENT text
    14: "if e<f {",            # col 5 is `<`   -- same token, different text
    20: "if abcde<f {",        # col 9 is `<`
    30: "if dup<lim {",        # col 7 is `<`   -- four copies of ONE statement
    40: "if dup<lim {",        # col 7 is `<`
    50: "if dup<lim {",        # col 7 is `<`
    60: "if dup<lim {",        # col 7 is `<`
    70: "// a line comment",
    71: "/* a block comment */",
    72: " * a doc-comment continuation line",
    80: "n := a+b",            # col 7 is `+`
    90: "\tif tab<x {",        # col 8 is `<`, counting the TAB as one byte
    100: "if a<b && c<d {",    # cols 5 and 12 are `<` -- two mutants on one line
}


def _go_file(path, clause, lines=GO_LINES):
    """Write GO_LINES out as a .go file, padded so the line numbers are real.

    The package clause has to MATCH THE DIRECTORY NAME or unresolvable_packages
    refuses the run before anything is measured — a real guard, and one that
    would otherwise red every test here with a diagnosis from the wrong
    subsystem now that these directories contain Go source at all.
    """
    os.makedirs(os.path.dirname(path), exist_ok=True)
    body = [f"package {clause}", "", "func F() {"]
    while len(body) < max(lines):
        body.append(lines.get(len(body) + 1, "\t_ = 0"))
    with open(path, "w") as fh:
        fh.write("\n".join(body) + "\n}\n")


def source_tree(root, lines=GO_LINES):
    """The two packages and two files every fixture entry in this file names."""
    for pkg in ("p", "q"):
        for name in ("a.go", "b.go"):
            _go_file(os.path.join(root, pkg, name), pkg, lines)
    return root


def entry(pkg, where, mutator, reason="reason", lines=GO_LINES):
    """One entry in the equivalents format, for the fixture code a survivor at
    `where` (`file:line:col`) sits on. The entry names that code, the offset in
    it, which copy of it and its count in the file, and no line (SPEC-020)."""
    file_, line, col = where.rsplit(":", 2)
    raw = lines[int(line)]
    code = raw.strip(" \t\r")
    offset = int(col) - (len(raw) - len(raw.lstrip(" \t\r")))
    nth = sum(1 for n, v in lines.items() if n <= int(line) and v.strip(" \t\r") == code)
    copies = sum(1 for v in lines.values() if v.strip(" \t\r") == code)
    return (f"{pkg}  {file_}  {mutator}  offset={offset}  nth={nth}  copies={copies}\n"
            f"    code: {code}\n    {reason}\n")


class MutationGateTest(unittest.TestCase):
    def gate(self, eq_path, mapping, packages=("./p/",)):
        out, err = io.StringIO(), io.StringIO()
        # A hermetic root, NOT the default ".". run()'s pre-flight guards walk
        # the tree they are given, so leaving this at the process cwd makes
        # every test below depend on what happens to sit in it — a stray
        # symlink anywhere under the working directory short-circuits run()
        # and reds all of them with a diagnosis from the wrong subsystem.
        with tempfile.TemporaryDirectory() as root:
            source_tree(root)
            # free_bytes pinned for the same reason root is: without it every
            # test here reads the REAL disk, and on a machine below the floor
            # all of them fail with a diagnosis from the wrong subsystem — 26
            # unrelated assertion failures in place of the one clear message
            # the pre-flight exists to give. The disk tests pass it explicitly.
            code = cm.run(eq_path, list(packages), runner_for(mapping),
                          out=out, err=err, root=root, free_bytes=500 * 1024**3,
                          cache_bytes=0)
        return code, out.getvalue(), err.getvalue()

    # --- the property the gate exists for ---

    def test_unadjudicated_survivor_fails(self):
        m = {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:10:5"))}
        code, _, err = self.gate(equivalents(self, ""), m)
        self.assertEqual(code, 1)
        self.assertIn("a.go:10:5", err)
        self.assertIn("not adjudicated", err)

    # VTT-298
    def test_adjudicated_survivor_passes(self):
        eq = equivalents(self, entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY", "assigns a value already held"))
        m = {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:10:5"))}
        code, out, _ = self.gate(eq, m)
        self.assertEqual(code, 0)
        self.assertIn("zero unadjudicated survivors", out)

    # VTT-1376
    def test_an_adjudication_whose_mutant_timed_out_is_not_called_stale(self):
        # THE SAME DEFECT FOUND IN check-ts-mutation.py on 2026-08-27. A
        # timeout is a detection for the verdict but NOT an evaluation, so it
        # is no evidence that an adjudication expired. `claimed` is built only
        # from survivors, so a timed-out adjudicated mutant falls out of it and
        # the gate demands the entry's deletion. check-mutation.py already says
        # "a timed-out mutant can be a genuine survivor", directly above the
        # very loop this test is about.
        eq = equivalents(self, entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY", "assigns a value already held"))
        m = {"./p/": gremlins_output(killed=9, timed_out=1,
                                     timed_out_locs=(("CONDITIONALS_BOUNDARY", "a.go:10:5"),))}
        code, out, err = self.gate(eq, m)
        self.assertEqual(code, 0, err)
        self.assertNotIn("no longer survives", out + err)
        self.assertIn("timed out", out)

    def test_no_survivors_passes(self):
        eq = equivalents(self, "")
        code, out, _ = self.gate(eq, {"./p/": gremlins_output()})
        self.assertEqual(code, 0)
        self.assertIn("zero unadjudicated survivors", out)

    # VTT-299
    def test_adjudication_is_matched_on_all_three_fields(self):
        """A different mutator or location at the same spot is NOT pre-approved."""
        eq = equivalents(self, entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY", "reason"))
        for survivor in [("ARITHMETIC_BASE", "a.go:10:5"),     # same place, other mutator
                         ("CONDITIONALS_BOUNDARY", "a.go:11:5")]:  # same mutator, other line
            with self.subTest(survivor):
                code, _, err = self.gate(eq, {"./p/": gremlins_output(survivor)})
                self.assertEqual(code, 1)
                self.assertIn("not adjudicated", err)

    def test_survivor_in_a_different_package_is_not_pre_approved(self):
        eq = equivalents(self, entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY", "reason"))
        m = {"./q/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:10:5"))}
        code, _, err = self.gate(eq, m, packages=("./q/",))
        self.assertEqual(code, 1)
        self.assertIn("not adjudicated", err)

    # --- a stale entry must not silently pre-approve a future survivor ---

    # VTT-1376
    def test_stale_entry_fails(self):
        eq = equivalents(self, entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY", "reason"))
        code, _, err = self.gate(eq, {"./p/": gremlins_output()})
        self.assertEqual(code, 1)
        self.assertIn("no longer survives", err)

    # --- too little disk is refused BEFORE the run, not discovered after it ---
    #
    # The corruption guards below catch a spoiled run. This catches the cause
    # before any of it is spent: gremlins copies the tree per mutant into
    # $TMPDIR, and `task check:mutation` grows GOCACHE without bound — measured
    # 2026-08-10, one full gate run consumed 7.6 GB of free space and left
    # GOCACHE 4 GB larger, which is how it reached 82 GB and filled a 228 GB
    # volume. When it fills, Bash itself stops working, so the failure does not
    # even present as a gate failure.

    def test_too_little_disk_refuses_before_running_anything(self):
        ran = []

        def runner(pkg):
            ran.append(pkg)
            return gremlins_output()

        eq = equivalents(self, "")
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            code = cm.run(eq, ["./p/"], runner, out=out, err=err, root=root,
                          free_bytes=3 * 1024**3, cache_bytes=0)
        self.assertEqual(code, 1)
        self.assertEqual(ran, [], "nothing may be measured on a disk this full")
        # The NUMBERS, both of them: an operator needs to know what they have
        # and what is wanted, not just that something is wrong.
        # "3" alone matched the TMPDIR PATH, which on this machine contains a
        # 3. Both numbers, spelled as the message spells them.
        self.assertIn("3.0 GiB free", err.getvalue())
        self.assertIn("24 GiB", err.getvalue())
        self.assertIn("go clean -cache", err.getvalue())

    def test_enough_disk_runs_normally(self):
        """The control. A floor that refuses every run gates nothing."""
        eq = equivalents(self, "")
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            code = cm.run(eq, ["./p/"], runner_for({}), out=out, err=err, root=root,
                          free_bytes=500 * 1024**3, cache_bytes=0)
        self.assertEqual(code, 0, err.getvalue())

    def test_the_floor_is_above_one_run_s_measured_cost(self):
        """A floor below what a run actually spends would let it start and die.

        7.6 GB is the measured cost of one full gate run. A floor at or under
        that is not a floor — it admits a run that cannot finish, which is the
        state this guard exists to prevent.
        """
        self.assertGreater(cm.MIN_FREE_BYTES, 8 * 1024**3)

    # --- the floor is a CLIFF; these pin the ramp in front of it ---
    #
    # The floor fails closed, but only once the volume is nearly gone, on a
    # machine that may by then be too full for Bash. The warning speaks while
    # there is still room to act, and never changes the exit code.

    def test_a_disk_heading_for_the_floor_warns_and_still_runs(self):
        """A WARNING, not a floor. Refusing here would be a new gate, and a gate
        change is its own reviewed decision (CLAUDE.md rule 2).

        `ran` is asserted, not just the exit code: a mutant that returned 0
        WITHOUT running anything would satisfy an exit-code-only test while
        reporting success over a gate that never executed.
        """
        ran = []

        def runner(pkg):
            ran.append(pkg)
            return gremlins_output()

        eq = equivalents(self, "")
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            code = cm.run(eq, ["./p/"], runner, out=out, err=err, root=root,
                          free_bytes=30 * 1024**3, cache_bytes=0)
        self.assertEqual(code, 0, err.getvalue())
        self.assertEqual(ran, ["./p/"], "a warning must not stop the measurement")
        self.assertIn("30.0 GiB free", err.getvalue())
        self.assertIn("24 GiB floor", err.getvalue())

    def test_a_roomy_disk_says_nothing_at_all(self):
        """The control, and the assertion that matters most.

        assertEqual on the WHOLE stream, not assertNotIn on a chosen word:
        review made the warning unconditional and reworded it, and a
        `assertNotIn("GOCACHE", ...)` control SURVIVED. A clean run writes
        nothing to stderr, so the strongest form is also the simplest.
        """
        eq = equivalents(self, "")
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            code = cm.run(eq, ["./p/"], runner_for({}), out=out, err=err, root=root,
                          free_bytes=500 * 1024**3, cache_bytes=0)
        self.assertEqual(code, 0, err.getvalue())
        self.assertEqual(err.getvalue(), "")

    def test_exactly_at_the_warning_mark_is_silent(self):
        """The boundary. `<` mutated to `<=` survives unless a test sits on the
        line -- this file already carries test_exactly_half_timed_out_is_accepted,
        written for that exact reason one screen up."""
        eq = equivalents(self, "")
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            cm.run(eq, ["./p/"], runner_for({}), out=out, err=err, root=root,
                   free_bytes=cm.CACHE_WARN_FREE_BYTES, cache_bytes=0)
        self.assertEqual(err.getvalue(), "")

    def test_the_warning_says_what_cleaning_the_cache_would_recover(self):
        """The du half, and the only thing it is for: an operator deciding
        whether `go clean -cache` is worth it needs the number."""
        eq = equivalents(self, "")
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            cm.run(eq, ["./p/"], runner_for({}), out=out, err=err, root=root,
                   free_bytes=30 * 1024**3, cache_bytes=37 * 1024**3)
        self.assertIn("37.0 GiB", err.getvalue())
        self.assertIn("go clean -cache", err.getvalue())

    def test_an_unmeasurable_cache_still_warns_without_the_recover_clause(self):
        """Fail SOFT, and note WHICH way. Because the trigger is free space, a
        du that cannot answer costs one clause of the message -- not the
        message. Under the first design, which triggered on cache size, the same
        failure suppressed the warning entirely."""
        eq = equivalents(self, "")
        out, err = io.StringIO(), io.StringIO()
        real, cm.cache_size = cm.cache_size, lambda _: None
        try:
            with tempfile.TemporaryDirectory() as root:
                cm.run(eq, ["./p/"], runner_for({}), out=out, err=err, root=root,
                       free_bytes=30 * 1024**3)
        finally:
            cm.cache_size = real
        self.assertIn("30.0 GiB free", err.getvalue())
        self.assertNotIn("go clean -cache", err.getvalue())

    def test_the_production_path_measures_the_cache_itself(self):
        """WIRING, not logic. Every other test here injects cache_bytes, so
        deleting the two lines that actually call cache_size(go_cache()) left
        the whole suite green and the feature dead in production. Review found
        that by deleting them."""
        eq = equivalents(self, "")
        out, err = io.StringIO(), io.StringIO()
        real, cm.cache_size = cm.cache_size, lambda _: 41 * 1024**3
        try:
            with tempfile.TemporaryDirectory() as root:
                code = cm.run(eq, ["./p/"], runner_for({}), out=out, err=err, root=root,
                              free_bytes=30 * 1024**3)
        finally:
            cm.cache_size = real
        self.assertEqual(code, 0, err.getvalue())
        self.assertIn("41.0 GiB", err.getvalue())

    def test_cache_size_measures_a_real_directory(self):
        """The measurement path, which no other test reaches -- the missing-dir
        test stops at the isdir guard. Review injected three mutants that all
        survived: dropping the *1024 (a 4 GiB cache reads as 4 MB), taking
        split()[-1] (parses the path, ValueError, None), and measuring $TMPDIR
        instead of the argument. A range, not equality: du reports allocated
        blocks, not bytes."""
        with tempfile.TemporaryDirectory() as d:
            with open(os.path.join(d, "payload"), "wb") as f:
                f.write(b"\0" * (5 * 1024**2))
            size = cm.cache_size(d)
        self.assertIsNotNone(size, "a readable directory must be measurable")
        self.assertGreaterEqual(size, 4 * 1024**2)
        self.assertLess(size, 64 * 1024**2)

    def test_a_partial_du_is_used_rather_than_discarded(self):
        """du exits NON-ZERO on an unreadable entry while still printing a good
        total, and GOCACHE produces that routinely -- gopls and any concurrent
        `go` command write and trim it while the editor is open. Review measured
        a real 450k-file cache exiting 1 over nine unreadable entries.

        Checking the exit status would return None here, and the advisory would
        then be silent on a healthy machine. A partial total can only
        UNDERSTATE, so using it risks a warning that is too quiet while
        discarding it risks no warning at all.
        """
        with tempfile.TemporaryDirectory() as d:
            with open(os.path.join(d, "payload"), "wb") as f:
                f.write(b"\0" * (5 * 1024**2))
            blocked = os.path.join(d, "blocked")
            os.mkdir(blocked)
            os.chmod(blocked, 0o000)
            try:
                if os.access(blocked, os.R_OK):
                    self.skipTest("running with rights that make an unreadable dir readable")
                size = cm.cache_size(d)
            finally:
                os.chmod(blocked, 0o700)
        self.assertIsNotNone(size, "a partial total must be used, not thrown away")
        self.assertGreaterEqual(size, 4 * 1024**2)

    def test_cache_size_reports_none_for_a_directory_that_is_not_there(self):
        self.assertIsNone(cm.cache_size(os.path.join(tempfile.gettempdir(), "no-such-cache-dir")))
        self.assertIsNone(cm.cache_size(""))

    def test_the_warning_mark_sits_a_few_runs_above_the_floor(self):
        """DERIVED, not a second independent guess at the same quantity. The
        first version of this asserted a bare constant against two hand-picked
        bounds and accepted anything in [9, 40) GiB -- it excluded 6-8 GiB and
        nothing else. Tying it to the floor and the measured run cost means a
        drift in either is caught here."""
        self.assertEqual(cm.CACHE_WARN_FREE_BYTES, cm.MIN_FREE_BYTES + 3 * cm.RUN_COST_BYTES)
        self.assertGreater(cm.CACHE_WARN_FREE_BYTES, cm.MIN_FREE_BYTES)
        self.assertGreater(cm.CACHE_WARN_FREE_BYTES, cm.WHOLE_RUN_MIN_FREE_BYTES)
        self.assertGreaterEqual(cm.RUN_COST_BYTES, 8 * 1024**3,
                                "one full run consumes a measured 7.6 GiB")

    # --- a run that could not apply or restore a mutation is NOT a measurement ---
    #
    # gremlins copies the tree per mutant into $TMPDIR. When the disk filled it
    # emitted, per mutant, an ERROR line — and then printed a normal summary and
    # EXITED 0. The gate never looked, so it produced confident, precise, wrong
    # numbers from a run that had measured nothing of the kind.
    #
    # Two distinct corruptions hide in there, and both are silent:
    #   failed to APPLY   — the mutation was never written, so the test ran
    #                       against CLEAN SOURCE. The verdict is about
    #                       unmutated code.
    #   failed to RESTORE — the mutation stays in the workdir file, so every
    #                       SUBSEQUENT mutant in that run is measured against
    #                       already-corrupted source.
    #
    # Measured on internal/rules, identical source both times: the corrupted run
    # tallied 467 of 555 mutant lines and invented seven "stale adjudications" —
    # entries a maintainer would have been told to DELETE, discarding real
    # reasoning and leaving the door open for a genuine future survivor.

    def _with_error(self, kind, *survivors, count=2, **kw):
        """gremlins' REAL error shape, not a tidy invention.

        log.Errorf goes through Writef with NO TRAILING NEWLINE, and
        executor.go formats the cause as "...%s - %s\n\t%v" — a TAB. So
        consecutive errors GLUE onto the previous one's cause line, and a run
        with 88 failures is not 88 tidy lines.

        The first version of this helper wrote one newline-terminated error
        with a "..." continuation, which gremlins cannot produce — and the
        regex written against it matched exactly one error of any number and
        dropped the cause. A fixture that models impossible output tests
        nothing but itself.
        """
        out = gremlins_output(*survivors, **kw)
        head, sep, tail = out.partition("\nMutation testing completed")
        errs = "".join(
            f"ERROR: failed to {kind} mutation at load.go:{i}:14 - RUNNABLE"
            f"\n\tcopy file: no space left on device"
            for i in range(count))
        return head + "\n" + errs + sep + tail

    def test_a_run_that_could_not_apply_a_mutation_is_refused(self):
        eq = equivalents(self, "")
        code, _, err = self.gate(eq, {"./p/": self._with_error("apply", count=2)})
        self.assertEqual(code, 1)
        # The CAUSE, which is the actionable half. Without it, "could not apply
        # a mutation" sends an operator looking for a bug in the gate.
        self.assertIn("no space left on device", err)
        # And ALL of them, not just the first. They glue together in real
        # output, and a regex anchored on the line start counts one.
        self.assertIn("2 mutation(s)", err)
        # And it must NOT be reported as a clean run. The whole defect is that
        # a corrupt measurement looked exactly like a good one.
        self.assertNotIn("zero unadjudicated survivors", err)

    def test_a_run_that_could_not_restore_a_mutation_is_refused(self):
        eq = equivalents(self, "")
        code, out, err = self.gate(eq, {"./p/": self._with_error("restore")})
        self.assertEqual(code, 1)
        self.assertNotIn("zero unadjudicated survivors", out)

    def test_a_corrupt_run_is_refused_even_when_it_reports_survivors_that_are_adjudicated(self):
        """The corruption outranks the verdict.

        This is the shape that actually shipped: a run with errors in it still
        produced a survivor list, the list still matched the equivalents file,
        and the gate said zero unadjudicated survivors — over numbers that
        described partly-unmutated source.
        """
        eq = equivalents(self, entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY", "reason"))
        m = {"./p/": self._with_error("apply", ("CONDITIONALS_BOUNDARY", "a.go:10:5"))}
        code, out, err = self.gate(eq, m)
        self.assertEqual(code, 1)
        self.assertNotIn("zero unadjudicated survivors", out)

    def test_an_ordinary_run_is_not_mistaken_for_a_corrupt_one(self):
        """The word ERROR in a test's own output must not red the gate.

        A guard that refuses any line containing "ERROR" would fail on a
        package whose tests legitimately log one — and the fix for THAT is
        usually to weaken the guard, which is how a gate starts lying.
        """
        out = gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:10:5"))
        noisy = out.replace("      KILLED", "      ERROR: some test logged this\n      KILLED", 1)
        eq = equivalents(self, entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY", "reason"))
        code, out2, err = self.gate(eq, {"./p/": noisy})
        self.assertEqual(code, 0)
        self.assertIn("zero unadjudicated survivors", out2)

    # --- the tally must account for every mutant line gremlins printed ---
    #
    # A generic check on top of the specific one: mutant count is a pure
    # function of the parsed source, so a summary that does not add up to the
    # per-mutant lines is proof of loss whatever the cause. The ENOSPC run
    # tallied 467 against 555 lines and nothing noticed.

    def test_a_summary_that_does_not_account_for_every_mutant_line_is_refused(self):
        eq = equivalents(self, "")
        # Three mutant lines printed, a summary claiming one.
        out = ("      KILLED CONDITIONALS_NEGATION at x.go:1:1\n"
               "      KILLED CONDITIONALS_NEGATION at x.go:2:1\n"
               "      KILLED CONDITIONALS_NEGATION at x.go:3:1\n"
               "Mutation testing completed in 1 seconds\n"
               "Killed: 1, Lived: 0, Not covered: 0\n"
               "Timed out: 0, Not viable: 0, Skipped: 0\n"
               "Test efficacy: 100.00%\n")
        code, _, err = self.gate(eq, {"./p/": out})
        self.assertEqual(code, 1)
        # Which number is which. Bare "3"/"1" could not tell "printed 3,
        # accounts for 1" from its reverse.
        self.assertIn("printed 3", err)
        self.assertIn("accounts for 1", err)

    def test_a_consistent_summary_passes(self):
        """The control. A tally check that refuses everything gates nothing."""
        eq = equivalents(self, "")
        out = ("      KILLED CONDITIONALS_NEGATION at x.go:1:1\n"
               "  NOT COVERED CONDITIONALS_NEGATION at x.go:2:1\n"
               "   NOT VIABLE CONDITIONALS_NEGATION at x.go:3:1\n"
               "Mutation testing completed in 1 seconds\n"
               "Killed: 1, Lived: 0, Not covered: 1\n"
               "Timed out: 0, Not viable: 1, Skipped: 0\n"
               "Test efficacy: 100.00%\n")
        code, out2, err = self.gate(eq, {"./p/": out})
        self.assertEqual(code, 0, err)

    def test_a_summary_that_does_not_parse_is_fatal_rather_than_skipped(self):
        """Fail closed on format drift, like the counts check beside it."""
        eq = equivalents(self, "")
        out = ("      KILLED CONDITIONALS_NEGATION at x.go:1:1\n"
               "Mutation testing completed in 1 seconds\n"
               "Killed: 1, Lived: 0, Not covered: 0, Ignored: 0\n"
               "Timed out: 0, Not viable: 0, Skipped: 0\n")
        code, _, err = self.gate(eq, {"./p/": out})
        self.assertEqual(code, 1)
        self.assertIn("check the pin", err)

    def test_a_run_that_measured_nothing_is_not_a_clean_sweep(self):
        """Zero mutants is a broken run, not a perfect one.

        Same class as the unresolvable-package and dropped-symlink guards: a
        green line over a run that established nothing. Every gated package has
        hundreds of mutants.
        """
        eq = equivalents(self, "")
        out = ("Mutation testing completed in 1 seconds\n"
               "Killed: 0, Lived: 0, Not covered: 0\n"
               "Timed out: 0, Not viable: 0, Skipped: 0\n")
        code, _, err = self.gate(eq, {"./p/": out})
        self.assertEqual(code, 1)
        self.assertIn("measured nothing", err)

    # --- an equivalence claim without a stated reason is not a claim ---

    def test_entry_without_a_reason_is_fatal(self):
        eq = equivalents(self, "p  a.go  CONDITIONALS_BOUNDARY  offset=5  nth=1  copies=1\n    code: if a<b {\n")
        code, _, err = self.gate(eq, {"./p/": gremlins_output()})
        self.assertEqual(code, 1)
        self.assertIn("no reason line", err)

    def test_malformed_entry_is_fatal(self):
        eq = equivalents(self, "p  a.go  CONDITIONALS_BOUNDARY\n    code: if a<b {\n    reason\n")
        code, _, err = self.gate(eq, {"./p/": gremlins_output()})
        self.assertEqual(code, 1)
        self.assertIn("want", err)

    def test_an_entry_without_a_code_line_is_fatal(self):
        eq = equivalents(self, "p  a.go  CONDITIONALS_BOUNDARY  offset=5  nth=1  copies=1\n    reason\n")
        code, _, err = self.gate(eq, {"./p/": gremlins_output()})
        self.assertEqual(code, 1)
        self.assertIn("no code line", err)

    def test_the_printed_placeholder_is_refused_as_a_reason(self):
        """Pasted unedited, the ready entry would excuse a mutant nobody judged."""
        eq = equivalents(self, "p  a.go  CONDITIONALS_BOUNDARY  offset=5  nth=1  copies=1\n"
                         "    code: if a<b {\n    <the observable that makes it equivalent>\n")
        code, out, err = self.gate(eq, {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:10:5"))})
        self.assertEqual(code, 1)
        self.assertIn("placeholder", err)
        self.assertNotIn("zero unadjudicated survivors", out)

    def test_a_code_line_keeps_a_trailing_no_break_space(self):
        """The code line is trimmed as the gate trims source, so what the gate
        prints, pasted back, names the same code."""
        path = equivalents(self, "p  a.go  CONDITIONALS_BOUNDARY  offset=5  nth=1  copies=1\n"
                           "    code: if a<b {\u00a0\n    reason\n")
        [e] = cm.read_equivalents(path)
        self.assertEqual(e.code, "if a<b {\u00a0")

    def test_a_hash_inside_code_is_not_a_comment(self):
        """Only a line whose FIRST character is `#` is a comment; code and
        reasons may carry one."""
        path = equivalents(self, '# a comment\n'
                           'p  a.go  CONDITIONALS_BOUNDARY  offset=5  nth=1  copies=1\n'
                           '    code: if s<"#" {\n'
                           '    a # in a reason is text\n')
        [e] = cm.read_equivalents(path)
        self.assertEqual(e.code, 'if s<"#" {')
        self.assertEqual(e.reason, "a # in a reason is text")

    def test_a_package_not_written_as_survivors_carry_it_is_refused(self):
        """`./p/` would match nothing, since survivors carry `p`; the parse says
        which spelling to use rather than leaving a stale entry to find."""
        eq = equivalents(self, "./p/  a.go  CONDITIONALS_BOUNDARY  offset=5  nth=1  copies=1\n"
                         "    code: if a<b {\n    reason\n")
        code, _, err = self.gate(eq, {"./p/": gremlins_output()})
        self.assertEqual(code, 1)
        self.assertIn("'p'", err)

    def test_missing_equivalents_file_is_fatal(self):
        code, _, err = self.gate("/nonexistent/equivalents.txt", {"./p/": gremlins_output()})
        self.assertEqual(code, 1)

    # --- a run dominated by timeouts is a broken measurement, not a pass ---

    def test_timeout_dominated_run_is_fatal(self):
        """Timed-out mutants are never evaluated, and gremlins' efficacy ignores them.

        Regression, and the sharpest self-inflicted one: adding two
        goroutine-waiting tests to internal/mcp turned a clean run (57 killed
        / 8 lived / 0 timed out) into 6 killed / 0 lived / 58 TIMED OUT — while
        gremlins still printed "Test efficacy: 100.00%", because efficacy is
        killed/(killed+lived). Parsing only LIVED lines passed it. 112 of 118
        mutants went unevaluated and the gate said clean.
        """
        m = {"./p/": gremlins_output(killed=6, timed_out=58)}   # 91%
        code, _, err = self.gate(equivalents(self, ""), m)
        self.assertEqual(code, 1)
        self.assertIn("TIMED OUT", err)
        self.assertIn("broken measurement", err)

    def test_minority_timeouts_count_as_detections(self):
        """A mutant that HANGS the suite was detected — the suite did not pass.

        internal/gateway is the real case: 6 of 33 (18%) time out, all
        CONDITIONALS_NEGATION in the WebSocket connection lifecycle, where a
        broken mutant hangs a real socket rather than failing fast. Patrik's
        ruling: count them as kills.
        """
        m = {"./p/": gremlins_output(killed=27, timed_out=6)}   # 18%
        code, _, _ = self.gate(equivalents(self, ""), m)
        self.assertEqual(code, 0)

    def test_the_cap_sits_between_the_two_observed_cases(self):
        """49% passes, 51% fails — calibrated against real runs, not taste.

        Measured: mcp-broken 91%, gateway 18%, mcp-fixed 2%. The cap has room
        on both sides rather than sitting next to either.
        """
        just_under = {"./p/": gremlins_output(killed=51, timed_out=49)}
        self.assertEqual(self.gate(equivalents(self, ""), just_under)[0], 0)
        just_over = {"./p/": gremlins_output(killed=49, timed_out=51)}
        self.assertEqual(self.gate(equivalents(self, ""), just_over)[0], 1)

    def test_timed_out_mutants_are_named_in_the_output(self):
        """A timed-out mutant can be a GENUINE SURVIVOR, so it must not vanish.

        Review counterexample: a lenient assertion over a value whose upper
        bound the mutation removes (`if d > ceiling { d = ceiling }` then
        sleep). gremlins reports TIMED OUT; applying that mutation by hand the
        suite PASSES in 60s. The mutant survives and this gate scores it as
        detected — so the minimum obligation is that it appears in the report.
        """
        m = {"./p/": gremlins_output(killed=9, timed_out=1,
                                     timed_out_locs=(("CONDITIONALS_NEGATION", "slow.go:9:7"),))}
        code, out, _ = self.gate(equivalents(self, ""), m)
        self.assertEqual(code, 0, "per the ruling a timeout is not itself a failure")
        self.assertIn("slow.go:9:7", out)
        self.assertIn("NOT measured", out)

    def test_unparseable_summary_counts_are_fatal(self):
        """No `Timed out:` line means the timeout check cannot run.

        Failing open would re-create the blind spot this gate was built after:
        a grep that never read that line reported two packages as "100%
        efficacy" while a quarter to a majority went unevaluated.
        """
        broken = ("      KILLED CONDITIONALS_NEGATION at x.go:1:1\n"
                  "Mutation testing completed in 1 seconds\n"
                  "TimedOut: 58\n")   # renamed field
        code, _, err = self.gate(equivalents(self, ""), {"./p/": broken})
        self.assertEqual(code, 1)
        self.assertIn("could not parse", err)

    def test_exactly_half_timed_out_is_accepted(self):
        """The boundary itself, which a mutation audit found unpinned.

        `> MAX_TIMEOUT_FRACTION` means 50% passes and 51% fails. Mutating `>`
        to `>=` survived because no test sat on the line. Recorded here so the
        decision is the code's, not the reader's.
        """
        m = {"./p/": gremlins_output(killed=50, timed_out=50)}
        self.assertEqual(self.gate(equivalents(self, ""), m)[0], 0)

    # --- a gremlins run that did not complete must not read as success ---

    def test_incomplete_gremlins_run_is_fatal(self):
        """No summary line means the run died; zero parsed survivors would
        otherwise look identical to a clean package."""
        code, _, err = self.gate(equivalents(self, ""), {"./p/": "panic: something broke"})
        self.assertEqual(code, 1)
        self.assertIn("did not complete", err)

    # --- parsing the real format ---

    def test_parses_gremlins_lived_lines(self):
        real = ("       LIVED CONDITIONALS_BOUNDARY at apply.go:141:15\n"
                "      KILLED CONDITIONALS_NEGATION at apply.go:100:44\n"
                "       LIVED CONDITIONALS_BOUNDARY at apply.go:144:30\n")
        got = cm.parse_survivors(real)
        self.assertEqual(got, [("apply.go:141:15", "CONDITIONALS_BOUNDARY"),
                               ("apply.go:144:30", "CONDITIONALS_BOUNDARY")])

    def test_killed_lines_are_never_counted_as_survivors(self):
        self.assertEqual(cm.parse_survivors("      KILLED CONDITIONALS_BOUNDARY at a.go:1:1\n"), [])

    def test_multiple_packages_are_all_checked(self):
        eq = equivalents(self, "")
        m = {"./p/": gremlins_output(), "./q/": gremlins_output(("ARITHMETIC_BASE", "b.go:2:2"))}
        code, _, err = self.gate(eq, m, packages=("./p/", "./q/"))
        self.assertEqual(code, 1, "a survivor in the SECOND package must still fail the gate")
        self.assertIn("b.go:2:2", err)


class EntryCheckTest(unittest.TestCase):
    """The static check of each entry against the tree, before any mutation run
    (SPEC-020).

    An entry whose code is a comment, or whose offset holds no token its
    mutator rewrites, names no mutant gremlins makes: it could only ever go
    stale, and the run takes half an hour to say so. Every rule here has a
    DELIBERATELY BROKEN entry that must fail, not only a sound one that passes.
    """

    def faults(self, text, lines=GO_LINES):
        """entry_faults over a hermetic tree, as the list of fault sentences."""
        with tempfile.TemporaryDirectory() as root:
            source_tree(root, lines)
            entries = cm.read_equivalents(equivalents(self, text))
            return [fault for _, fault in cm.entry_faults(entries, root=root)]

    def gate(self, text, mapping=None):
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            source_tree(root)
            code = cm.run(equivalents(self, text), ["./p/"], runner_for(mapping or {}),
                          out=out, err=err, root=root, free_bytes=500 * 1024**3,
                          cache_bytes=0)
        return code, out.getvalue(), err.getvalue()

    def test_a_key_on_a_line_comment_is_rejected(self):
        [fault] = self.faults(entry("p", "a.go:70:1", "CONDITIONALS_BOUNDARY"))
        self.assertIn("COMMENT", fault)

    def test_a_key_on_a_block_comment_is_rejected(self):
        """`/*`, which a check testing only `//` does not match."""
        [fault] = self.faults(entry("p", "a.go:71:1", "CONDITIONALS_BOUNDARY"))
        self.assertIn("COMMENT", fault)

    def test_a_key_on_a_doc_comment_continuation_is_rejected(self):
        """A line whose first non-space is `*`, the middle of a /** block."""
        [fault] = self.faults(entry("p", "a.go:72:3", "CONDITIONALS_BOUNDARY"))
        self.assertIn("COMMENT", fault)

    def test_a_key_whose_column_holds_a_token_the_mutator_cannot_apply_to(self):
        """Offset 7 of `n := a+b` is the `+`. ARITHMETIC_BASE lives there;
        CONDITIONALS_BOUNDARY cannot."""
        [fault] = self.faults(entry("p", "a.go:80:7", "CONDITIONALS_BOUNDARY"))
        # The token as the message reports it: the code is quoted in the same
        # sentence, so a bare "+" would match the code and not the finding.
        self.assertIn("holds '+", fault)

    def test_the_same_column_is_accepted_for_the_mutator_that_does_live_there(self):
        """The control that stops the rule above from refusing everything."""
        self.assertEqual(self.faults(entry("p", "a.go:80:7", "ARITHMETIC_BASE")), [])

    def test_a_key_one_column_off_is_rejected(self):
        """Offset 5 of `if a<b {` is the `<`; offset 6 is the `b` beside it."""
        self.assertEqual(len(self.faults(entry("p", "a.go:10:6", "CONDITIONALS_BOUNDARY"))), 1)

    def test_a_sound_key_is_accepted(self):
        self.assertEqual(self.faults(entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY")), [])

    # VTT-302
    def test_an_entry_whose_code_stands_nowhere_in_its_file_is_reported(self):
        [fault] = self.faults("p  a.go  CONDITIONALS_BOUNDARY  offset=5  nth=1  copies=1\n"
                              "    code: if zz<y {\n    reason\n")
        self.assertIn("stands 0 time(s)", fault)

    def test_a_key_naming_a_file_that_is_not_there_is_rejected(self):
        text = entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY").replace("a.go", "gone.go", 1)
        [fault] = self.faults(text)
        self.assertIn("gone.go", fault)

    # VTT-302
    def test_an_entry_whose_copies_differ_from_the_tree_is_reported(self):
        text = entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY").replace("copies=1", "copies=2")
        [fault] = self.faults(text)
        self.assertIn("stands 1 time(s)", fault)
        self.assertIn("copies=2", fault)

    def test_two_entries_for_one_copy_are_reported(self):
        """One mutant can be excused once; a second entry on its key is a
        duplicate, not a second claim."""
        one = entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY")
        faults = self.faults(one + one)
        self.assertTrue(faults)
        self.assertTrue(all("2 entries" in f for f in faults), faults)

    def test_an_entry_whose_nth_exceeds_its_copies_is_reported(self):
        text = entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY").replace("nth=1", "nth=2")
        [fault] = self.faults(text)
        self.assertIn("nth=2", fault)

    def test_a_mutator_with_no_rule_is_fatal_rather_than_silently_skipped(self):
        """A mutator this check cannot place must FAIL rather than pass:
        "unknown means fine" is how a check reports nothing over a broken entry."""
        [fault] = self.faults(entry("p", "a.go:10:5", "NO_SUCH_MUTATOR"))
        self.assertIn("NO_SUCH_MUTATOR", fault)

    def test_the_gate_itself_fails_and_names_the_key(self):
        """Through run(), not just the helper: a check nothing calls does not run."""
        code, out, err = self.gate(entry("p", "a.go:70:1", "CONDITIONALS_BOUNDARY"))
        self.assertEqual(code, 1, "an entry on a comment must FAIL the gate")
        self.assertIn("// a line comment", err)
        self.assertIn("COMMENT", err)
        self.assertNotIn("zero unadjudicated survivors", out)

    def test_a_suspect_key_is_not_also_told_to_delete_itself(self):
        """An entry on a comment is stale as well as faulty; the fault is the
        one message it gets, since "remove the entry" beside it would lose the
        reasoning."""
        code, _, err = self.gate(entry("p", "a.go:70:1", "CONDITIONALS_BOUNDARY"))
        self.assertEqual(code, 1, "a suspect key must still FAIL the gate")
        self.assertIn("// a line comment", err)
        self.assertNotIn("remove the entry", err)

    def test_a_sound_file_of_keys_does_not_red_the_gate(self):
        """The control at the gate level."""
        code, _, err = self.gate(entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY"),
                                 {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:10:5"))})
        self.assertEqual(code, 0, err)

    # VTT-302
    def test_every_real_adjudication_still_points_at_its_mutant(self):
        """THE ACCEPTANCE ASSERTION, against the real tree and the real file."""
        repo = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        entries = cm.read_equivalents(os.path.join(repo, "tools", "mutation-equivalents.txt"))
        self.assertGreater(len(entries), 30, "the real file must not have gone empty under this")
        self.assertEqual(cm.entry_faults(entries, root=repo), [],
                         "every entry in tools/mutation-equivalents.txt must name code that "
                         "stands in its file as often as it records, at a token its mutator "
                         "rewrites")


class MatchingTest(unittest.TestCase):
    """An entry claims a survivor by the code it sits on, never by its line
    (SPEC-020). An edit that only moves the code must not force a re-judgment;
    an edit to the code itself must."""

    def gate(self, eq_path, mapping, lines=GO_LINES, packages=("./p/",)):
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            source_tree(root, lines)
            code = cm.run(eq_path, list(packages), runner_for(mapping),
                          out=out, err=err, root=root, free_bytes=500 * 1024**3,
                          cache_bytes=0)
        return code, out.getvalue(), err.getvalue()

    # VTT-298
    def test_a_survivor_whose_line_moved_is_still_claimed(self):
        """A line inserted above an adjudicated mutant moves it and leaves its
        code as it was."""
        eq = equivalents(self, entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY"))
        code, _, err = self.gate(eq, {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:10:5"))})
        self.assertEqual(code, 0, err)
        shifted = {n + 1: v for n, v in GO_LINES.items()}
        code, out, err = self.gate(eq, {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:11:5"))},
                                   lines=shifted)
        self.assertEqual(code, 0, err)
        self.assertNotIn("ADJUDICATION MOVED", err)
        self.assertIn("zero unadjudicated survivors", out)

    # VTT-298
    def test_a_reindented_line_is_still_claimed(self):
        """Indentation is a move: the offset counts from the trimmed line."""
        eq = equivalents(self, entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY"))
        indented = {**GO_LINES, 10: "\t\tif a<b {"}
        code, _, err = self.gate(eq, {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:10:7"))},
                                 lines=indented)
        self.assertEqual(code, 0, err)

    # VTT-298
    def test_a_tab_indented_survivor_resolves_to_its_offset_in_the_trimmed_line(self):
        """`\\tif tab<x {`: gremlins names the `<` at byte column 8, a tab
        counting one byte, and the entry names offset 7 of the trimmed line."""
        eq = equivalents(self, entry("p", "a.go:90:8", "CONDITIONALS_BOUNDARY"))
        with open(eq) as fh:
            self.assertIn("offset=7", fh.read())
        code, _, err = self.gate(eq, {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:90:8"))})
        self.assertEqual(code, 0, err)

    # VTT-299
    def test_a_survivor_on_other_code_at_an_entrys_old_position_is_not_claimed(self):
        """The code at the entry's position was edited, so a survivor there is
        a mutant nobody judged, and the entry is reported."""
        eq = equivalents(self, entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY"))
        edited = {**GO_LINES, 10: "if a<c {"}
        code, _, err = self.gate(eq, {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:10:5"))},
                                 lines=edited)
        self.assertEqual(code, 1)
        self.assertIn("a.go:10:5 CONDITIONALS_BOUNDARY SURVIVED and is not adjudicated", err)
        self.assertIn("if a<b {", err)

    # VTT-299
    def test_a_survivor_on_a_different_statement_is_not_paired(self):
        """10 and 14 carry the same mutator and the same operator, and they are
        DIFFERENT CLAIMS."""
        eq = equivalents(self, entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY", "reasoned"))
        m = {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:14:5"))}
        code, _, err = self.gate(eq, m)
        self.assertEqual(code, 1)
        self.assertNotIn("ADJUDICATION MOVED", err)
        self.assertIn("no longer survives", err)
        self.assertIn("not adjudicated", err)

    # VTT-299
    def test_two_mutants_of_one_mutator_on_one_line_are_two_claims(self):
        """`if a<b && c<d {` carries two CONDITIONALS_BOUNDARY mutants, and an
        entry for the first does not excuse the second."""
        first = entry("p", "a.go:100:5", "CONDITIONALS_BOUNDARY")
        code, _, err = self.gate(equivalents(self, first),
                                 {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:100:12"))})
        self.assertEqual(code, 1)
        self.assertIn("a.go:100:12 CONDITIONALS_BOUNDARY SURVIVED and is not adjudicated", err)
        both = equivalents(self, first + entry("p", "a.go:100:12", "CONDITIONALS_BOUNDARY"))
        code, _, err = self.gate(both, {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:100:5"),
                                                               ("CONDITIONALS_BOUNDARY", "a.go:100:12"))})
        self.assertEqual(code, 0, err)

    # VTT-299
    def test_a_second_copy_of_an_adjudicated_line_is_reported_unadjudicated(self):
        """`if dup<lim {` stands four times. One entry excuses one mutant on it;
        a second surviving copy is a mutant nobody judged."""
        eq = equivalents(self, entry("p", "a.go:30:7", "CONDITIONALS_BOUNDARY"))
        m = {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:30:7"),
                                     ("CONDITIONALS_BOUNDARY", "a.go:40:7"))}
        code, _, err = self.gate(eq, m)
        self.assertEqual(code, 1)
        unclaimed = [l for l in err.splitlines() if "not adjudicated" in l]
        self.assertEqual(len(unclaimed), 1, err)
        self.assertIn("a.go:40:7", unclaimed[0])
        self.assertIn("nth=2", err)

    # VTT-299
    def test_an_entry_on_one_copy_does_not_claim_another_copys_survivor(self):
        """The judged copy's mutant is killed and another copy's survives: that
        survivor is a mutant nobody judged, though its code is the same."""
        eq = equivalents(self, entry("p", "a.go:30:7", "CONDITIONALS_BOUNDARY"))
        code, _, err = self.gate(eq, {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:40:7"))})
        self.assertEqual(code, 1)
        self.assertIn("a.go:40:7 CONDITIONALS_BOUNDARY SURVIVED and is not adjudicated", err)
        self.assertIn("no longer survives", err)

    def test_two_entries_on_two_identical_lines_claim_both(self):
        eq = equivalents(self, entry("p", "a.go:30:7", "CONDITIONALS_BOUNDARY", "first")
                         + entry("p", "a.go:40:7", "CONDITIONALS_BOUNDARY", "second"))
        m = {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:30:7"),
                                     ("CONDITIONALS_BOUNDARY", "a.go:40:7"))}
        code, out, err = self.gate(eq, m)
        self.assertEqual(code, 0, err)
        self.assertIn("zero unadjudicated survivors", out)

    # VTT-1376
    def test_two_entries_for_one_code_and_one_survivor_leave_one_stale(self):
        eq = equivalents(self, entry("p", "a.go:30:7", "CONDITIONALS_BOUNDARY", "first")
                         + entry("p", "a.go:40:7", "CONDITIONALS_BOUNDARY", "second"))
        m = {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:30:7"))}
        code, _, err = self.gate(eq, m)
        self.assertEqual(code, 1)
        self.assertIn("no longer survives", err)
        self.assertNotIn("not adjudicated", err)

    # VTT-300
    def test_one_entry_claims_one_of_two_survivors_on_its_key(self):
        """Should two mutants ever share a key, one entry excuses one of them."""
        e = cm.Entry("p", "a.go", "CONDITIONALS_BOUNDARY", 5, 1, 1, "if a<b {", "reason")
        key = cm.entry_key(e)
        claimed, unadjudicated, stale = cm.claims([e], [(key, "first"), (key, "second")], [])
        self.assertEqual((claimed, unadjudicated, stale), (["first"], [(key, "second")], []))

    def test_claims_takes_survivors_before_timeouts(self):
        """A timeout is not an evaluation, so an entry is not spent on one while
        a survivor on its key is unclaimed."""
        e = cm.Entry("p", "a.go", "CONDITIONALS_BOUNDARY", 5, 1, 1, "if a<b {", "reason")
        key = cm.entry_key(e)
        claimed, unadjudicated, stale = cm.claims([e], [(key, "lived")], [(key, "hung")])
        self.assertEqual((claimed, unadjudicated, stale), (["lived"], [], []))

    def test_a_survivor_in_an_ungated_subdirectory_is_claimed(self):
        """gremlins recurses into a package's ungated subdirectories and names
        their files relative to the package."""
        eq = equivalents(self, entry("p", "sub/c.go:10:5", "CONDITIONALS_BOUNDARY"))
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            source_tree(root)
            _go_file(os.path.join(root, "p", "sub", "c.go"), "sub")
            code = cm.run(eq, ["./p/"],
                          runner_for({"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "sub/c.go:10:5"))}),
                          out=out, err=err, root=root, free_bytes=500 * 1024**3, cache_bytes=0)
        self.assertEqual(code, 0, err.getvalue())

    # VTT-303
    def test_a_survivor_is_resolved_against_the_source_the_run_measured(self):
        """The tree is edited while gremlins runs: a line goes in at the top of
        a.go. The survivor's position names the source gremlins mutated."""
        eq = equivalents(self, entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY"))
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            source_tree(root)

            def runner(pkg):
                _go_file(os.path.join(root, "p", "a.go"), "p",
                         {n + 1: v for n, v in GO_LINES.items()})
                return gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:10:5"))

            code = cm.run(eq, ["./p/"], runner, out=out, err=err, root=root,
                          free_bytes=500 * 1024**3, cache_bytes=0)
        self.assertEqual(code, 0, err.getvalue())

    # VTT-304
    def test_a_survivor_whose_line_cannot_be_read_fails_the_gate(self):
        for where in ("a.go:9999:5", "gone.go:10:5"):
            with self.subTest(where):
                code, out, err = self.gate(equivalents(self, ""),
                                           {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", where))})
                self.assertEqual(code, 1)
                self.assertIn("cannot be read", err)
                self.assertNotIn("zero unadjudicated survivors", out)

    # VTT-304
    def test_a_survivor_outside_its_trimmed_line_fails_the_gate(self):
        """A column in the indentation or past the end names no code on the line."""
        for where in ("a.go:90:1", "a.go:10:99"):
            with self.subTest(where):
                code, out, err = self.gate(equivalents(self, ""),
                                           {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", where))})
                self.assertEqual(code, 1)
                self.assertIn("cannot be read", err)
                self.assertNotIn("offset=0", err)

    def test_an_unadjudicated_survivor_is_printed_as_a_ready_entry(self):
        """Pasted as printed, the entry parses and claims the survivor once its
        reason is written, so nobody works out an offset or a count by hand."""
        m = {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:40:7"))}
        code, _, err = self.gate(equivalents(self, ""), m)
        self.assertEqual(code, 1)
        block = err.split("with the reason:\n", 1)[1].split("\n")[:2]
        self.assertEqual(block, ["p  a.go  CONDITIONALS_BOUNDARY  offset=7  nth=2  copies=4",
                                 "    code: if dup<lim {"])
        code, _, err = self.gate(equivalents(self, "\n".join(block) + "\n    reasoned\n"), m)
        self.assertEqual(code, 0, err)


def _pkg_dir(root, rel, clause, with_test=True):
    """Create <root>/<rel>/ containing a .go file declaring `package <clause>`."""
    d = os.path.join(root, rel)
    os.makedirs(d, exist_ok=True)
    with open(os.path.join(d, "thing.go"), "w") as fh:
        fh.write(f"package {clause}\n\nfunc F() int {{ return 1 }}\n")
    if with_test:
        with open(os.path.join(d, "thing_test.go"), "w") as fh:
            fh.write(f"package {clause}\n")
    return d


class PackageResolutionTest(unittest.TestCase):
    """A package gremlins cannot resolve reports EVERY mutant as killed.

    gremlins picks a mutant's test target by walking up from the mutated file
    for a directory whose NAME equals the declared package name. A `package
    main` in a directory not named `main` has no such ancestor, so it falls
    back to the bare MODULE PATH — `go test github.com/owner/repo` — which
    does not resolve. That exits 1, and exit 1 is exactly what gremlins scores
    as KILLED. Every mutant becomes a false kill in ~11ms and the gate prints
    a clean measurement for a run that never executed a single test.

    Found 2026-08-04 by review, in a change that was ADDING cmd/vtt to the
    gate on the strength of "91 killed, 0 lived, ~9s". `go test ./cmd/vtt/`
    alone takes 29s, and a PROVABLY EQUIVALENT mutant (state_dump.go:153,
    `>` -> `>=`, reassigning the same value) was reported KILLED. tools/toolgen
    had the same shape and had been in the gated set all along.

    Verifying a KILLABLE mutant cannot catch this — a constant "everything
    dies" verdict passes that check too. Hence a structural guard rather than
    a sampled one.
    """

    def test_a_package_whose_directory_matches_its_clause_is_resolvable(self):
        with tempfile.TemporaryDirectory() as root:
            _pkg_dir(root, "internal/identity", "identity")
            self.assertEqual(cm.unresolvable_packages(["./internal/identity/"], root=root), [])

    def test_package_main_in_a_mismatched_directory_is_reported(self):
        with tempfile.TemporaryDirectory() as root:
            _pkg_dir(root, "cmd/vtt", "main")
            bad = cm.unresolvable_packages(["./cmd/vtt/"], root=root)
            self.assertEqual(len(bad), 1, "package main in a dir not named 'main' is unresolvable")
            self.assertEqual(bad[0][0], "./cmd/vtt/")
            self.assertEqual(bad[0][1], "main", "the DECLARED package name")
            self.assertEqual(bad[0][2], "vtt", "the DIRECTORY name that fails to match it")

    def test_any_mismatch_counts_not_only_package_main(self):
        # The failure is name inequality, not the word "main". A package
        # deliberately named differently from its directory breaks identically.
        with tempfile.TemporaryDirectory() as root:
            _pkg_dir(root, "internal/rules", "ruleset")
            self.assertEqual(len(cm.unresolvable_packages(["./internal/rules/"], root=root)), 1)

    def test_the_gate_fails_and_explains_rather_than_reporting_a_clean_run(self):
        with tempfile.TemporaryDirectory() as root:
            _pkg_dir(root, "cmd/vtt", "main")
            eq = equivalents(self, "")
            buf_out, buf_err = io.StringIO(), io.StringIO()
            code = cm.run(eq, packages=["./cmd/vtt/"], runner=runner_for({}),
                          out=buf_out, err=buf_err, root=root)
            self.assertEqual(code, 1, "an unmeasurable package must FAIL, never report ok")
            self.assertIn("cmd/vtt", buf_err.getvalue())
            self.assertNotIn("ok  cmd/vtt", buf_out.getvalue(),
                             "the gate must not print a clean line for a package it cannot measure")

    def test_test_only_package_clauses_are_ignored(self):
        # An external test package (foo_test) sits beside the real one and must
        # not be mistaken for the declaration.
        with tempfile.TemporaryDirectory() as root:
            d = _pkg_dir(root, "internal/store", "store")
            with open(os.path.join(d, "zz_external_test.go"), "w") as fh:
                fh.write("package store_test\n")
            self.assertEqual(cm.unresolvable_packages(["./internal/store/"], root=root), [])

    def test_every_gated_package_in_the_real_tree_is_resolvable(self):
        # The guard pointed at the actual PACKAGES list. This is the assertion
        # that would have stopped cmd/vtt and toolgen being gated at all.
        repo = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        self.assertEqual(cm.unresolvable_packages(cm.PACKAGES, root=repo), [],
                         "every gated package must be one gremlins can actually resolve")


class SubpackageRecursionTest(unittest.TestCase):
    """A gated parent must not re-measure a gated child.

    `gremlins unleash ./internal/rules/` RECURSES: it mutates files under
    internal/rules/conformance/ too, and reports them relative to the package
    it was pointed at — `conformance/conformance.go:207:11`. When BOTH are in
    PACKAGES that is wrong twice over:

      1. The same mutant is measured under two keys. An adjudication written
         for ('internal/rules/conformance', 'conformance.go:207:11') does not
         match ('internal/rules', 'conformance/conformance.go:207:11'), so the
         gate reports an already-excused survivor as unadjudicated — and the
         only way to green it would be a DUPLICATE entry that then drifts.
      2. It is measured twice, costing the runtime twice. internal/adventure's
         run carried 23 of its conformance child's mutants; internal/rules'
         carried 60.

    Found 2026-08-04 while measuring internal/rules: two survivors turned up in
    a file that is not in internal/rules. The gate was green and honest
    throughout — internal/adventure/conformance simply had no survivors to
    double-report — which is exactly why nothing pointed at it.

    Excluding via gremlins' own --exclude-files rather than filtering results
    here is deliberate: check-mutation.py's header records that 8 of 9 defects
    across five review rounds lived in hand-rolled enforcement code. Filtering
    survivors by path would also silently drop mutants from subpackages that
    are NOT separately gated, converting a visible gap into an invisible one.
    """

    def test_the_printed_statuses_are_pinned_on_the_command_line(self):
        """An environment variable must not be able to silence this gate.

        `--output-statuses` defaults to EMPTY and gremlins binds it through
        viper, so GREMLINS_UNLEASH_OUTPUT_STATUSES — or a .gremlins.yaml
        anywhere up the tree — beats an unset flag. MEASURED 2026-08-10 with
        `=k` exported on internal/adventure: the LIVED line vanished while the
        summary still said `Lived: 1`. This gate reads survivors from the
        LINES, so it reported zero survivors and PASSED over a real one.

        Passing the flag explicitly makes the environment irrelevant.
        """
        args = cm.gremlins_args("./internal/rules/", ["./internal/rules/"])
        self.assertIn("--output-statuses", args)
        letters = args[args.index("--output-statuses") + 1]
        # lived, not-covered, timed-out, killed, not-viable, skipped
        # (report/logger.go:58-74). Every status that reaches the summary must
        # also reach the lines, or the tally check below is comparing two
        # different populations.
        self.assertEqual(sorted(letters), sorted("lctkvs"))



    def test_a_gated_child_is_excluded_from_its_parents_run(self):
        args = cm.gremlins_args("./internal/rules/",
                                ["./internal/rules/", "./internal/rules/conformance/"])
        self.assertIn("--exclude-files", args)
        self.assertIn("^conformance/", args, "the child's path RELATIVE to the parent")

    def test_an_ungated_subdirectory_is_left_alone(self):
        # Not gated separately => the parent is the only thing measuring it,
        # so excluding it would drop those mutants silently.
        args = cm.gremlins_args("./internal/rules/", ["./internal/rules/"])
        self.assertNotIn("--exclude-files", args)

    def test_a_sibling_is_not_mistaken_for_a_child(self):
        args = cm.gremlins_args("./internal/rules/",
                                ["./internal/rules/", "./internal/rulesets/"])
        self.assertNotIn("--exclude-files", args,
                         "internal/rulesets is NOT under internal/rules despite the prefix")

    def test_a_parent_is_not_excluded_from_its_childs_run(self):
        args = cm.gremlins_args("./internal/rules/conformance/",
                                ["./internal/rules/", "./internal/rules/conformance/"])
        self.assertNotIn("--exclude-files", args)

    def test_every_gated_child_is_excluded_not_just_the_first(self):
        args = cm.gremlins_args("./a/", ["./a/", "./a/b/", "./a/c/"])
        self.assertIn("^b/", args)
        self.assertIn("^c/", args)

    def test_the_real_packages_list_excludes_its_real_children(self):
        # DERIVED from PACKAGES, not hardcoded: a hardcoded
        # ("./internal/adventure/", "^conformance/") pair keeps PASSING if
        # internal/adventure is ever removed from PACKAGES, so the one
        # assertion that would have caught this bug goes silently vacuous
        # exactly when the list changes under it.
        norm = [p.strip("./").rstrip("/") for p in cm.PACKAGES]
        pairs = [(p, c) for p in norm for c in norm if c.startswith(p + "/")]
        self.assertTrue(pairs, "no gated parent/child pair left in PACKAGES — this test is vacuous")
        for parent, child in pairs:
            args = cm.gremlins_args(f"./{parent}/", cm.PACKAGES)
            self.assertIn(f"^{child[len(parent) + 1:]}/", args,
                          f"{parent} must exclude its gated child {child}")


class DroppedSymlinkTest(unittest.TestCase):
    """gremlins SILENTLY drops symlinks, and a test that needs one then fails
    for a reason that has nothing to do with the mutation.

    gremlins copies the module before mutating it. That copy is a filepath.Walk
    whose handler `copyPath` (workdir.go:142) switches on `mode.IsDir()` and
    `mode.IsRegular()` — a symlink is NEITHER, so it falls through the switch
    and is skipped without an error. In the copy the path simply is not there.

    Any test that reads it then fails in the copy, ALWAYS, for every mutant,
    exiting 1 — and exit 1 is what gremlins scores as KILLED, so the package
    reports 100% efficacy having detected nothing. This is the same
    constant-verdict failure
    as PackageResolutionTest above, reached by a different route, and it is
    equally invisible: the output is indistinguishable from a well-tested
    package.

    Found 2026-08-05 while testing whether --integration could gate cmd/vtt.
    It could not, and neither could the renamed-worktree measurement that
    tools/mutation-scope.md had published as "75 killed, no genuine survivors
    among the 77 evaluated". Both were this artifact:
    scenarios/testdata/dnd45e-minimal-adventures/goblin-ambush is a symlink,
    cmd/vtt's scenario tests boot a server against that directory, and in the
    copy it is empty -- "adventures dir ... contains no adventures".

    The allowlist takes a REASON per entry, and the reason names which packages
    the symlink makes unmeasurable. That is the whole point of recording it:
    a bare "we know about this one" would let the next person gate a package
    the entry already forbids.
    """

    def _tree(self, root, link_at, target="target"):
        os.makedirs(os.path.join(root, "adventures", target), exist_ok=True)
        link = os.path.join(root, link_at)
        os.makedirs(os.path.dirname(link), exist_ok=True)
        os.symlink(os.path.join(root, "adventures", target), link)
        return link

    def test_a_symlink_outside_the_allowlist_is_reported(self):
        with tempfile.TemporaryDirectory() as root:
            self._tree(root, "scenarios/testdata/fixture/goblin")
            self.assertEqual(cm.dropped_symlinks(root=root, allowed={}),
                             ["scenarios/testdata/fixture/goblin"])

    def test_an_allowlisted_symlink_is_accepted(self):
        with tempfile.TemporaryDirectory() as root:
            self._tree(root, "scenarios/testdata/fixture/goblin")
            allowed = {"scenarios/testdata/fixture/goblin": "recorded, with its consequence"}
            self.assertEqual(cm.dropped_symlinks(root=root, allowed=allowed), [])

    def test_a_symlink_to_a_DIRECTORY_is_reported(self):
        # The real case, and the one os.walk is most likely to hide: a
        # symlinked directory lands in dirnames, not filenames.
        with tempfile.TemporaryDirectory() as root:
            self._tree(root, "scenarios/link-to-dir")
            self.assertTrue(os.path.isdir(os.path.join(root, "scenarios/link-to-dir")))
            self.assertEqual(cm.dropped_symlinks(root=root, allowed={}),
                             ["scenarios/link-to-dir"])

    def test_a_regular_file_is_not_reported(self):
        with tempfile.TemporaryDirectory() as root:
            os.makedirs(os.path.join(root, "pkg"))
            with open(os.path.join(root, "pkg", "real.go"), "w") as fh:
                fh.write("package pkg\n")
            self.assertEqual(cm.dropped_symlinks(root=root, allowed={}), [])

    def test_vendored_and_git_trees_are_not_walked(self):
        # node_modules is full of symlinks and is not part of the Go module;
        # walking it would make the guard both slow and permanently red.
        with tempfile.TemporaryDirectory() as root:
            self._tree(root, "node_modules/.bin/tsc")
            self._tree(root, ".git/annex/link")
            self.assertEqual(cm.dropped_symlinks(root=root, allowed={}), [])

    def test_a_symlink_NAMED_like_a_vendored_dir_is_still_reported(self):
        # The pruning must not shadow the check: a symlink named node_modules
        # is a dropped symlink like any other, and skipping it because of its
        # name is how a guard grows a hole shaped like its own exclusion list.
        with tempfile.TemporaryDirectory() as root:
            self._tree(root, "node_modules")
            self.assertEqual(cm.dropped_symlinks(root=root, allowed={}), ["node_modules"])

    def test_an_allowlist_entry_without_a_reason_is_fatal(self):
        # Same rule as tools/mutation-equivalents.txt: an excuse with no
        # argument is how a real gap becomes a permanent one in writing.
        with tempfile.TemporaryDirectory() as root:
            self._tree(root, "scenarios/x/link")
            with self.assertRaises(cm.EquivalentsError):
                cm.dropped_symlinks(root=root, allowed={"scenarios/x/link": "   "})

    def test_the_gate_fails_and_names_the_symlink_rather_than_measuring(self):
        with tempfile.TemporaryDirectory() as root:
            _pkg_dir(root, "internal/thing", "thing")
            self._tree(root, "scenarios/x/link")
            eq = equivalents(self, "")
            buf_out, buf_err = io.StringIO(), io.StringIO()
            code = cm.run(eq, packages=["./internal/thing/"], runner=runner_for({}),
                          out=buf_out, err=buf_err, root=root)
            self.assertEqual(code, 1, "an unrecorded symlink must FAIL the gate")
            self.assertIn("scenarios/x/link", buf_err.getvalue())
            self.assertNotIn("zero unadjudicated survivors", buf_out.getvalue(),
                             "the gate must not report a clean run it cannot vouch for")

    def test_the_real_tree_carries_no_unrecorded_symlink(self):
        # The live assertion. If someone adds a symlink, this fails until they
        # record which packages it makes unmeasurable.
        repo = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        self.assertEqual(cm.dropped_symlinks(root=repo), [],
                         "a symlink gremlins drops must be recorded with its consequence")

    def test_the_allowlist_is_not_vacuous(self):
        # Guards against the entry being deleted along with the symlink and the
        # test above quietly becoming an assertion about nothing.
        repo = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        found = cm.dropped_symlinks(root=repo, allowed={})
        self.assertEqual(sorted(found), sorted(cm.ALLOWED_SYMLINKS),
                         "ALLOWED_SYMLINKS must list exactly the symlinks that exist — if one "
                         "was removed, delete its entry too, or a prohibition nobody can satisfy "
                         "stays in writing")


class TimeoutAdviceTest(unittest.TestCase):
    """What the gate tells a reader about a mutant it did not evaluate.

    Every timeout line used to end "if this persists, make the test that blocks
    under it fail fast", naming ONE cause of three. On 2026-08-29 that advice
    sent a session hunting a hang that did not exist: all 179 mutants in
    client/src/view/scene-plan.ts came back Timeout inside a full `task check`,
    while a standalone container run of the same file killed 172 of them and two
    of the supposedly hung mutants died in about a second. Nothing blocked.

    The other cause is machine contention. The two call for different actions,
    and only the first is "fix a test". A warm test cache is not one: each run
    compiles into a build cache of its own (PrivateCacheTest), which holds no
    test result for gremlins' baseline to be answered from.
    """

    def gate(self, mapping, packages=("./p/",)):
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            source_tree(root)
            code = cm.run(equivalents(self, ""), list(packages), runner_for(mapping),
                          out=out, err=err, root=root, free_bytes=500 * 1024**3,
                          cache_bytes=0)
        return code, out.getvalue(), err.getvalue()

    def test_the_advice_names_both_causes_and_no_other(self):
        code, out, err = self.gate({"./p/": gremlins_output(killed=9, timed_out=1)})
        self.assertEqual(code, 0, err)
        low = out.lower()
        # Phrases, not bare words: "blocks" also occurs in the starvation
        # clause ("nothing blocks at all") and "alone" inside "standalone", so
        # asserting either would pass with the clause it names deleted.
        self.assertIn("a test that blocks", low)
        self.assertIn("starved", low)
        self.assertIn("two different failures", low)
        for gone in ("collapsed", "test cache", "clear_test_cache", "(3)"):
            self.assertNotIn(gone, low)

    def test_a_majority_of_timeouts_names_no_warm_cache(self):
        with self.assertRaises(cm.EquivalentsError) as caught:
            cm.run_package("./p/", lambda pkg: gremlins_output(killed=1, timed_out=9))
        text = str(caught.exception)
        self.assertIn("starved", text)
        self.assertNotIn("cache", text)

    def test_the_advice_refuses_to_licence_a_test_change_from_one_run(self):
        """The actionable half. Naming the causes and then saying "fix it"
        would leave the reader exactly where the old advice did."""
        code, out, err = self.gate({"./p/": gremlins_output(killed=9, timed_out=1)})
        self.assertEqual(code, 0, err)
        self.assertIn("do not change a test", out.lower())

    def test_the_advice_is_printed_once_however_many_mutants_timed_out(self):
        """Three hundred copies of a paragraph is why nobody reads one."""
        m = {"./p/": gremlins_output(killed=9, timed_out=3),
             "./q/": gremlins_output(killed=9, timed_out=2)}
        code, out, err = self.gate(m, packages=("./p/", "./q/"))
        self.assertEqual(code, 0, err)
        self.assertEqual(out.lower().count("starved"), 1)
        self.assertEqual(out.count("timed out:"), 5,
                         "every unevaluated mutant is still named, one line each")

    def test_a_run_with_no_timeouts_gives_no_advice(self):
        code, out, err = self.gate({})
        self.assertEqual(code, 0, err)
        self.assertNotIn("starved", out.lower())


class StaleLineTest(unittest.TestCase):
    """What the stale line tells its reader (VTT-308). The gate does not look
    up what became of the mutant under an entry's key, and a survivor beside
    the entry may be nobody's, so the line names where to look and picks no
    remedy itself. SENTENCES is the line after "no longer survives", whole."""

    SENTENCES = (
        "under that key (the fields and code just named): this run reports no surviving "
        "or timed-out mutant under it, and that alone does not say the mutant was "
        "killed.",
        "This run found this entry's code in that file on as many lines as the entry "
        "records, so a survivor printed on other code is on another line than that "
        "code, unless the file changed between that count and the measuring of its "
        "mutants.",
        "Look above, in this same run's output, for a survivor in that file.",
        "If one is printed unadjudicated, with an entry ready to paste under it, "
        "compare its header and code line with this entry's: it may be this entry's "
        "mutant under another key.",
        "Read this entry's reason against that mutant where it stands in the file, not "
        "against the code line printed there alone.",
        "If the reason describes that mutant and holds there, re-key this entry instead "
        "of deleting it: give it the header and code line printed there.",
        "If it describes that mutant and no longer holds, this entry is wrong: remove "
        "it.",
        "If it does not describe that mutant, the survivor is another mutant.",
        "In both of those cases that survivor needs a test or an entry of its own.",
        "If one is printed as a survivor the gate cannot read (VTT-304), it may be this "
        "entry's mutant too: leave this entry as it is until a run can read that "
        "survivor.",
        "When no survivor above is this entry's mutant, make the mutation by hand and "
        "run the tests, since this run's output does not show a kill: if a test now "
        "kills the mutant, remove the entry so it cannot pre-approve a future survivor; "
        "if none does, leave the entry and find out why this run did not report its "
        "mutant.",
    )

    def gate(self, eq_path, mapping, lines=GO_LINES):
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            source_tree(root, lines)
            code = cm.run(eq_path, ["./p/"], runner_for(mapping), out=out, err=err, root=root,
                          free_bytes=500 * 1024**3, cache_bytes=0)
        return code, out.getvalue(), err.getvalue()

    def split(self, err):
        """(the stale lines, every other line of the output joined)."""
        lines = err.splitlines()
        return ([l for l in lines if "no longer survives" in l],
                "\n".join(l for l in lines if "no longer survives" not in l))

    # VTT-308
    def test_a_stale_line_names_the_same_runs_unadjudicated_survivor_in_its_file(self):
        eq = equivalents(self, entry("p", "a.go:30:7", "CONDITIONALS_BOUNDARY"))
        code, _, err = self.gate(eq, {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:40:7"))})
        self.assertEqual(code, 1)
        [stale], rest = self.split(err)
        self.assertIn("a.go:40:7 CONDITIONALS_BOUNDARY SURVIVED and is not adjudicated", rest)
        self.assertLess(err.index("a.go:40:7"), err.index(stale), "the survivor is printed above")
        self.assertIn("p a.go CONDITIONALS_BOUNDARY offset=7 nth=1 on `if dup<lim {`", stale)
        for sentence in self.SENTENCES:
            with self.subTest(sentence[:48]):
                self.assertIn(sentence, stale)
                self.assertNotIn(sentence, rest)
        self.assertTrue(stale.endswith("no longer survives " + " ".join(self.SENTENCES)), stale)
        self.assertNotIn("If the code was edited", stale)
        self.assertLess(stale.index("in this same run's output"), stale.index("remove the entry"),
                        "where to look comes before the removal")
        self.assertEqual(stale.count("no longer survives"), 1)
        self.assertNotIn("not adjudicated", stale)

    def test_the_stale_line_is_the_same_with_and_without_a_survivor_beside_it(self):
        """The gate picks no message from what it holds: beside an unadjudicated
        survivor, beside one it cannot read, or alone, the entry gets one line."""
        eq = equivalents(self, entry("p", "a.go:30:7", "CONDITIONALS_BOUNDARY"))
        _, _, beside = self.gate(eq, {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:40:7"))})
        _, _, unread = self.gate(eq, {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:30:99"))})
        _, _, alone = self.gate(eq, {"./p/": gremlins_output()})
        [with_survivor], _ = self.split(beside)
        [with_unreadable], others = self.split(unread)
        [without], rest = self.split(alone)
        self.assertEqual(with_survivor, without)
        self.assertEqual(with_unreadable, without)
        self.assertIn("cannot be read", others)
        self.assertLess(unread.index("cannot be read"), unread.index(with_unreadable),
                        "the survivor the gate cannot read is printed above")
        self.assertEqual(rest, "")

    def test_a_refused_entry_and_a_claimed_one_get_no_stale_line(self):
        """The other direction. An entry whose own code was edited away is
        refused and told to correct itself; an entry that claims its survivor
        is told nothing."""
        eq = equivalents(self, entry("p", "a.go:10:5", "CONDITIONALS_BOUNDARY"))
        survivor = {"./p/": gremlins_output(("CONDITIONALS_BOUNDARY", "a.go:10:5"))}
        code, out, err = self.gate(eq, survivor, lines={**GO_LINES, 10: "if a<c {"})
        self.assertEqual(code, 1)
        self.assertIn("stands 0 time(s)", err)
        code_ok, out_ok, err_ok = self.gate(eq, survivor)
        self.assertEqual(code_ok, 0, err_ok)
        for text in (out + err, out_ok + err_ok):
            for phrase in ("no longer survives", "remove the entry") + self.SENTENCES:
                with self.subTest(phrase[:48]):
                    self.assertNotIn(phrase, text)


def git(repo, *args):
    return subprocess.run(["git", "-C", repo, *args], capture_output=True, text=True,
                          check=True).stdout.strip()


class BranchRepo(unittest.TestCase):
    """A real repository whose `origin/main` is its first commit. `p` and `q`
    are gated, `p/kid` is a gated child of `p`, `p/sub` is an ungated
    subdirectory of it, and `loose` is gated by nothing."""

    PACKAGES = ["./p/", "./p/kid/", "./q/"]
    FILES = ("p/a.go", "p/a_test.go", "p/sub/c.go", "p/kid/k.go", "q/b.go", "loose/l.go")

    def setUp(self):
        self.repo = os.path.realpath(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.repo, True)
        git(self.repo, "init", "-q")
        git(self.repo, "config", "user.email", "t@example.com")
        git(self.repo, "config", "user.name", "t")
        for rel in self.FILES:
            clause = os.path.basename(os.path.dirname(rel))
            self.write(rel, f"package {clause}\n\nfunc F() {{}}\n")
        self.base = self.commit("base")
        git(self.repo, "update-ref", "refs/remotes/origin/main", self.base)

    def write(self, rel, text, mode="w"):
        path = os.path.join(self.repo, rel)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, mode) as fh:
            fh.write(text)

    def add_line(self, rel, text="var Added = 1 + 1\n"):
        self.write(rel, text, mode="a")

    def commit(self, message):
        git(self.repo, "add", "-A")
        git(self.repo, "commit", "-q", "-m", message)
        return git(self.repo, "rev-parse", "HEAD")

    def changed(self):
        return cm.changed_lines(packages=self.PACKAGES, root=self.repo)


class ChangedLinesTest(BranchRepo):
    """The lines a branch changed, per gated package (VTT-1377, VTT-1380,
    VTT-1381)."""

    # VTT-1378
    def test_a_tree_equal_to_its_base_answers_no_package(self):
        self.assertEqual(self.changed(), (self.base, {}))

    # VTT-1377
    def test_a_changed_line_is_answered_under_its_package_and_named_from_it(self):
        """Committed on the branch or not, and in an ungated subdirectory too."""
        self.add_line("q/b.go")
        self.commit("on the branch")
        self.add_line("p/a.go")
        self.add_line("p/sub/c.go", "var Added = 1 + 1\nvar Other = 2\n")
        self.assertEqual(self.changed(), (self.base, {"p": {"a.go": {4}, "sub/c.go": {4, 5}},
                                                     "q": {"b.go": {4}}}))

    # VTT-1377
    def test_the_base_is_where_the_branch_left_origin_main(self):
        """`origin/main` has moved on since: what it changed is not the
        branch's, and the commit answered is the merge base."""
        git(self.repo, "checkout", "-q", "-b", "work")
        self.add_line("p/a.go")
        self.commit("on the branch")
        git(self.repo, "checkout", "-q", "-b", "theirs", self.base)
        self.add_line("q/b.go")
        tip = self.commit("on main")
        git(self.repo, "update-ref", "refs/remotes/origin/main", tip)
        git(self.repo, "checkout", "-q", "work")
        self.assertEqual(self.changed(), (self.base, {"p": {"a.go": {4}}}))

    # VTT-1377
    def test_a_change_to_a_test_file_alone_answers_nothing(self):
        self.add_line("p/a_test.go")
        self.assertEqual(self.changed(), (self.base, {}))

    def test_a_change_to_an_ungated_package_alone_answers_nothing(self):
        self.add_line("loose/l.go")
        self.assertEqual(self.changed(), (self.base, {}))

    # VTT-1377
    def test_a_change_under_a_gated_child_answers_nothing_for_the_parent(self):
        self.add_line("p/kid/k.go")
        self.assertEqual(self.changed(), (self.base, {"p/kid": {"k.go": {4}}}))

    # VTT-1380
    def test_an_untracked_gated_go_file_is_refused_by_name(self):
        self.write("q/new.go", "package x\n\nvar New = 1 + 1\n")
        with self.assertRaises(cm.EquivalentsError) as refused:
            self.changed()
        self.assertIn("q/new.go", str(refused.exception))
        self.assertIn("git add -N", str(refused.exception))
        git(self.repo, "add", "-N", "q/new.go")
        self.assertEqual(self.changed(), (self.base, {"q": {"new.go": {1, 2, 3}}}))

    # VTT-1380
    def test_an_untracked_file_no_mutant_can_sit_in_is_not_refused(self):
        """A test file, a file that is not Go, Go that nothing gates, and Go
        that git ignores."""
        self.write("q/new_test.go", "package x\n")
        self.write("q/notes.txt", "notes\n")
        self.write("loose/new.go", "package x\n")
        self.write("q/ignored.go", "package x\n")
        with open(os.path.join(self.repo, ".git", "info", "exclude"), "a") as f:
            f.write("ignored.go\n")
        self.assertEqual(self.changed(), (self.base, {}))

    # VTT-1381
    def test_a_base_that_does_not_resolve_is_refused(self):
        self.add_line("p/a.go")
        git(self.repo, "update-ref", "-d", "refs/remotes/origin/main")
        with self.assertRaises(cm.EquivalentsError) as refused:
            self.changed()
        self.assertIn("origin/main", str(refused.exception))
        self.assertIn("git fetch origin main", str(refused.exception))

    def test_the_base_is_origin_main_and_not_a_local_main(self):
        """A local `main` that resolves does not stand in for it."""
        git(self.repo, "checkout", "-q", "-b", "work")
        git(self.repo, "branch", "-f", "main", self.base)
        git(self.repo, "update-ref", "-d", "refs/remotes/origin/main")
        with self.assertRaises(cm.EquivalentsError):
            self.changed()
        self.assertEqual(cm.BASE_REF, "origin/main")

    def test_a_diff_that_could_not_be_read_is_refused(self):
        """`added_lines` answers None for a file it could not look at."""
        self.add_line("p/a.go")
        real, cm.prose.added_lines = cm.prose.added_lines, lambda base, **kw: None
        try:
            with self.assertRaises(cm.EquivalentsError):
                self.changed()
        finally:
            cm.prose.added_lines = real

    # VTT-1377
    def test_a_diff_git_would_colour_still_answers_the_changed_line(self):
        self.add_line("p/a.go")
        for setting in ("color.ui", "color.diff"):
            with self.subTest(setting):
                git(self.repo, "config", setting, "always")
                self.assertEqual(self.changed(), (self.base, {"p": {"a.go": {4}}}))
                git(self.repo, "config", "--unset", setting)

    # VTT-1377
    def test_go_that_gitattributes_calls_binary_still_answers_the_changed_line(self):
        self.write(".gitattributes", "*.go -diff\n")
        self.add_line("p/a.go")
        self.assertEqual(self.changed(), (self.base, {"p": {"a.go": {4}}}))

    # VTT-1377
    def test_go_shown_through_a_filter_still_answers_the_changed_line(self):
        self.write(".gitattributes", "*.go diff=blank\n")
        git(self.repo, "config", "diff.blank.textconv", "true")
        self.add_line("p/a.go")
        self.assertEqual(self.changed(), (self.base, {"p": {"a.go": {4}}}))

    # VTT-1377
    def test_a_file_moved_into_a_gated_package_answers_every_line_of_it(self):
        """Unedited, and edited on the way: its code has just become gated,
        and gremlins, reading from inside the package, sees a new file."""
        git(self.repo, "mv", "loose/l.go", "q/moved.go")
        self.assertEqual(self.changed(), (self.base, {"q": {"moved.go": {1, 2, 3}}}))
        self.add_line("q/moved.go")
        self.assertEqual(self.changed(), (self.base, {"q": {"moved.go": {1, 2, 3, 4}}}))

    # VTT-1377
    def test_a_file_renamed_inside_a_package_answers_every_line_of_it(self):
        git(self.repo, "mv", "p/a.go", "p/z.go")
        self.commit("renamed")
        self.assertEqual(self.changed(), (self.base, {"p": {"z.go": {1, 2, 3}}}))

    # VTT-1377
    def test_a_changed_file_that_is_no_text_leaves_the_lines_readable(self):
        with open(os.path.join(self.repo, "art.png"), "wb") as fh:
            fh.write(b"\x89PNG\r\n\x1a\n\xff\xfe\x00")
        git(self.repo, "add", "art.png")
        self.add_line("p/a.go")
        self.assertEqual(self.changed(), (self.base, {"p": {"a.go": {4}}}))
        here = os.getcwd()
        os.chdir(self.repo)
        try:
            self.assertEqual(cm.prose.added_lines("origin/main"), {"p/a.go": {4}})
        finally:
            os.chdir(here)

    def test_the_other_readers_of_the_diff_still_see_a_move_as_a_move(self):
        """`check:new-prose` and `check:comments` read `added_lines` as it
        stands by default: a file moved unedited adds no line of theirs."""
        git(self.repo, "mv", "p/a.go", "p/z.go")
        here = os.getcwd()
        os.chdir(self.repo)
        try:
            self.assertEqual(cm.prose.added_lines("origin/main"), {})
        finally:
            os.chdir(here)

    def test_the_lines_are_read_by_the_one_diff_reader(self):
        """D3: the step holds no second reader of `git diff`."""
        asked = []
        real = cm.prose.added_lines

        def spy(base, **kw):
            asked.append(base)
            return real(base, **kw)

        self.add_line("p/a.go")
        cm.prose.added_lines = spy
        try:
            self.changed()
        finally:
            cm.prose.added_lines = real
        self.assertEqual(asked, ["origin/main"])

    def test_the_diff_reader_admits_every_gated_package(self):
        """A skip added to `in_scope` must not narrow this gate unseen."""
        for pkg in cm.PACKAGES:
            with self.subTest(pkg):
                self.assertTrue(cm.prose.in_scope(pkg.strip("./").rstrip("/") + "/file.go"))

    def test_the_working_directory_is_left_where_it_was(self):
        here = os.getcwd()
        self.add_line("p/a.go")
        self.changed()
        self.assertEqual(os.getcwd(), here)


CB = "CONDITIONALS_BOUNDARY"


class ScopedInvocationTest(unittest.TestCase):
    """How gremlins is started over a branch's changed lines (VTT-1377). The
    argv, the directory and the environment are asserted; that the pinned
    gremlins honours them is seen in a real run and in no test here."""

    FAMILY = ["./internal/rules/", "./internal/rules/conformance/"]

    def scoped(self, env=None):
        return cm.invocation("./internal/rules/", "/cache", "/bin/gremlins", base="origin/main",
                             env=env or {}, root="/repo", packages=self.FAMILY)

    # VTT-1377
    def test_the_scoped_argv_names_the_base_and_no_path(self):
        whole = cm.gremlins_args("./internal/rules/", self.FAMILY)
        scoped = cm.gremlins_args("./internal/rules/", self.FAMILY, base="origin/main")
        self.assertEqual(scoped[scoped.index("--diff") + 1], "origin/main")
        self.assertFalse([a for a in scoped if a.startswith(("./", "internal"))], scoped)
        del scoped[scoped.index("--diff"):scoped.index("--diff") + 2]
        self.assertEqual(scoped, [a for a in whole if a != "./internal/rules/"],
                         "every flag the whole run pins, the gated child's exclusion included")
        self.assertIn("^conformance/", scoped)
        self.assertIn("./internal/rules/", whole)
        self.assertNotIn("--diff", whole)

    # VTT-1377
    def test_a_scoped_run_starts_in_the_packages_own_directory(self):
        argv, directory, _ = self.scoped()
        self.assertEqual(directory, os.path.join("/repo", "internal/rules"))
        self.assertEqual(argv[0], "/bin/gremlins")
        self.assertEqual(argv[1:], cm.gremlins_args("./internal/rules/", self.FAMILY,
                                                    base="origin/main"))

    def test_a_whole_run_starts_at_the_root_and_names_the_package(self):
        argv, directory, env = cm.invocation("./internal/rules/", "/cache", "/bin/gremlins",
                                             env={"GIT_EXTERNAL_DIFF": "x"}, root="/repo",
                                             packages=self.FAMILY)
        self.assertEqual(directory, "/repo")
        self.assertEqual(argv, ["/bin/gremlins"] + cm.gremlins_args("./internal/rules/",
                                                                    self.FAMILY))
        self.assertEqual(env, {"GIT_EXTERNAL_DIFF": "x", "GOCACHE": "/cache"})

    def settings(self, env):
        return [(env[f"GIT_CONFIG_KEY_{i}"], env[f"GIT_CONFIG_VALUE_{i}"])
                for i in range(int(env["GIT_CONFIG_COUNT"]))]

    # VTT-1377
    def test_git_is_told_to_answer_from_the_package_with_no_context(self):
        _, _, env = self.scoped()
        self.assertEqual(sorted(self.settings(env)),
                         [("diff.context", "0"), ("diff.mnemonicPrefix", "false"),
                          ("diff.noprefix", "false"), ("diff.relative", "true"),
                          ("diff.renames", "false")])

    # VTT-1377
    def test_git_is_told_to_detect_no_rename(self):
        """From inside the package a rename's other half is out of view, so
        both readings of the diff are made with none detected."""
        _, _, env = self.scoped()
        self.assertIn(("diff.renames", "false"), self.settings(env))

    # VTT-1377
    def test_the_settings_follow_any_the_caller_already_holds(self):
        """git reads them in order and the last one wins."""
        held = {"GIT_CONFIG_COUNT": "2",
                "GIT_CONFIG_KEY_0": "diff.context", "GIT_CONFIG_VALUE_0": "9",
                "GIT_CONFIG_KEY_1": "user.name", "GIT_CONFIG_VALUE_1": "t",
                "GIT_EXTERNAL_DIFF": "/usr/bin/true", "HOME": "/home/t"}
        _, _, env = self.scoped(held)
        got = self.settings(env)
        self.assertEqual(got[:2], [("diff.context", "9"), ("user.name", "t")])
        self.assertEqual(len(got), 2 + len(cm.SCOPED_GIT_SETTINGS))
        self.assertIn(("diff.context", "0"), got[2:])
        self.assertIn(("diff.relative", "true"), got[2:])
        self.assertNotIn("GIT_EXTERNAL_DIFF", env)
        self.assertEqual(env["HOME"], "/home/t")
        self.assertEqual(held["GIT_CONFIG_COUNT"], "2", "the caller's own is not written to")

    def test_a_count_git_could_not_read_is_refused(self):
        with self.assertRaises(cm.EquivalentsError):
            self.scoped({"GIT_CONFIG_COUNT": "many"})

    def test_run_package_hands_back_every_mutant_with_its_status(self):
        out = gremlins_output((CB, "a.go:10:5"), killed=0, killed_locs=[(CB, "a.go:11:5")],
                              skipped=[(CB, "a.go:14:5")],
                              timed_out_locs=[(CB, "a.go:20:9")])
        survivors, timed_out, mutants = cm.run_package("./p/", lambda pkg: out)
        self.assertEqual(survivors, [("a.go:10:5", CB)])
        self.assertEqual(timed_out, [("a.go:20:9", CB)])
        self.assertEqual(sorted(mutants), [("KILLED", CB, "a.go:11:5"), ("LIVED", CB, "a.go:10:5"),
                                           ("SKIPPED", CB, "a.go:14:5"),
                                           ("TIMED OUT", CB, "a.go:20:9")])


class ScopedJudgeTest(unittest.TestCase):
    """What `task check` judges: the mutants on the lines a branch changed,
    here handed to run() as the scope changed_lines answers."""

    COMMIT = "c0ffee" + "5" * 34

    def gate(self, eq_path, mapping, changed, packages=("./p/",)):
        """run() over `changed`, {package: {file: lines}}; (code, out, err, ran)."""
        ran = []

        def runner(pkg):
            ran.append(pkg)
            return mapping[pkg]

        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            source_tree(root)
            code = cm.run(eq_path, list(packages), runner, out=out, err=err, root=root,
                          free_bytes=500 * 1024**3, cache_bytes=0,
                          scope=(self.COMMIT, changed))
        return code, out.getvalue(), err.getvalue(), ran

    def scoped(self, *survivors, killed=(), skipped=(), **kw):
        """A scoped run's output: nothing ran but what is named."""
        return gremlins_output(*survivors, killed=0, killed_locs=killed, skipped=skipped, **kw)

    # VTT-1377
    def test_only_mutants_on_changed_lines_are_judged(self):
        """Line 10 of p/a.go changed. gremlins ran its mutant and skipped the
        rest, and q, where nothing changed, is not run at all."""
        m = {"./p/": self.scoped(killed=[(CB, "a.go:10:5")],
                                 skipped=[(CB, "a.go:11:5"), (CB, "a.go:14:5"), (CB, "b.go:10:5")])}
        code, out, err, ran = self.gate(equivalents(self, ""), m, {"p": {"a.go": {10}}},
                                        packages=("./p/", "./q/"))
        self.assertEqual(code, 0, err)
        self.assertEqual(ran, ["./p/"])
        self.assertIn("ok  p:", out)
        self.assertNotIn("ok  q:", out)
        self.assertIn(self.COMMIT[:12], out)
        self.assertIn("zero unadjudicated survivors", out)

    # VTT-1377
    def test_an_unadjudicated_survivor_on_a_changed_line_fails(self):
        m = {"./p/": self.scoped((CB, "a.go:10:5"), skipped=[(CB, "a.go:11:5")])}
        code, out, err, _ = self.gate(equivalents(self, ""), m, {"p": {"a.go": {10}}})
        self.assertEqual(code, 1)
        self.assertIn("p a.go:10:5 CONDITIONALS_BOUNDARY SURVIVED and is not adjudicated", err)
        block = err.split("with the reason:\n", 1)[1].split("\n")[:2]
        self.assertEqual(block, ["p  a.go  CONDITIONALS_BOUNDARY  offset=5  nth=1  copies=1",
                                 "    code: if a<b {"])
        self.assertNotIn("zero unadjudicated survivors", out)
        claimed = equivalents(self, "\n".join(block) + "\n    reasoned\n")
        code, out, err, _ = self.gate(claimed, m, {"p": {"a.go": {10}}})
        self.assertEqual(code, 0, err)
        self.assertIn("zero unadjudicated survivors", out)

    # VTT-1376
    def test_an_entry_on_unchanged_code_is_not_called_stale(self):
        """One entry sits on a line of the package that was run and one in a
        package that was not; neither is matched against the run."""
        eq = equivalents(self, entry("p", "a.go:14:5", CB) + entry("q", "a.go:10:5", CB))
        m = {"./p/": self.scoped(killed=[(CB, "a.go:10:5")], skipped=[(CB, "a.go:14:5")])}
        code, out, err, ran = self.gate(eq, m, {"p": {"a.go": {10}}}, packages=("./p/", "./q/"))
        self.assertEqual(code, 0, err)
        self.assertEqual(ran, ["./p/"])
        self.assertNotIn("no longer survives", out + err)

    # VTT-1376
    def test_a_scoped_run_calls_no_entry_stale_on_a_changed_line(self):
        """The entry's own mutant ran and was killed. A whole run fails on
        that entry; the run over changed lines says nothing of it."""
        eq = equivalents(self, entry("p", "a.go:10:5", CB))
        m = {"./p/": self.scoped(killed=[(CB, "a.go:10:5")])}
        code, out, err, _ = self.gate(eq, m, {"p": {"a.go": {10}}})
        self.assertEqual(code, 0, err)
        self.assertNotIn("no longer survives", out + err)
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            source_tree(root)
            whole = cm.run(eq, ["./p/"], runner_for(m), out=out, err=err, root=root,
                           free_bytes=500 * 1024**3, cache_bytes=0)
        self.assertEqual(whole, 1)
        self.assertIn("no longer survives", err.getvalue())

    # VTT-1379
    def test_a_scope_that_matched_no_file_is_not_a_clean_run(self):
        """Line 10 changed and holds a mutant, and gremlins skipped it with
        every other."""
        m = {"./p/": self.scoped(skipped=[(CB, "a.go:10:5"), (CB, "a.go:11:5")])}
        code, out, err, _ = self.gate(equivalents(self, ""), m, {"p": {"a.go": {10}}})
        self.assertEqual(code, 1)
        self.assertIn("skipped", err)
        self.assertIn("a.go", err)
        self.assertIn("`if a<b {`", err)
        self.assertNotIn("`if c>d {`", err, "the skipped mutant on an unchanged line is no fault")
        self.assertNotIn("zero unadjudicated survivors", out)

    # VTT-1379
    def test_a_mutant_run_outside_the_changed_lines_fails(self):
        """Killed, or surviving under an entry that claims it: a mutant that
        ran on line 14 was not run by the scope this step computed."""
        claimed = equivalents(self, entry("p", "a.go:14:5", CB))
        for eq, m in ((equivalents(self, ""),
                       self.scoped(killed=[(CB, "a.go:10:5"), (CB, "a.go:14:5")])),
                      (claimed, self.scoped((CB, "a.go:14:5"), killed=[(CB, "a.go:10:5")]))):
            with self.subTest(m):
                code, out, err, _ = self.gate(eq, {"./p/": m}, {"p": {"a.go": {10}}})
                self.assertEqual(code, 1)
                self.assertIn("a.go", err)
                self.assertIn("`if e<f {`", err)
                self.assertNotIn("`if a<b {`", err, "the mutant on the changed line is no fault")
                self.assertNotIn("zero unadjudicated survivors", out)

    def test_a_mutant_in_a_file_the_step_did_not_compute_fails(self):
        m = {"./p/": self.scoped(killed=[(CB, "a.go:10:5"), (CB, "b.go:10:5")])}
        code, _, err, _ = self.gate(equivalents(self, ""), m, {"p": {"a.go": {10}}})
        self.assertEqual(code, 1)
        self.assertIn("b.go", err)

    def test_a_changed_line_with_nothing_to_mutate_passes(self):
        """Line 70 is a comment. The package is run, every mutant is skipped,
        and none of them sits on a changed line."""
        m = {"./p/": self.scoped(skipped=[(CB, "a.go:10:5"), (CB, "a.go:11:5")])}
        code, out, err, ran = self.gate(equivalents(self, ""), m, {"p": {"a.go": {70}}})
        self.assertEqual(code, 0, err)
        self.assertEqual(ran, ["./p/"])
        self.assertIn("zero unadjudicated survivors", out)

    def test_a_whole_run_needs_more_room_than_a_run_over_changed_lines(self):
        """Between the two floors the scoped run measures and the whole run
        starts nothing; each names its own floor."""
        self.assertGreater(cm.WHOLE_RUN_MIN_FREE_BYTES, cm.MIN_FREE_BYTES)
        between = (cm.MIN_FREE_BYTES + cm.WHOLE_RUN_MIN_FREE_BYTES) // 2
        m = {"./p/": self.scoped(killed=[(CB, "a.go:10:5")])}
        ran = []

        def runner(pkg):
            ran.append(pkg)
            return m[pkg]

        for scope, code, started, floor in (((self.COMMIT, {"p": {"a.go": {10}}}), 0, ["./p/"],
                                             cm.MIN_FREE_BYTES),
                                            (None, 1, [], cm.WHOLE_RUN_MIN_FREE_BYTES)):
            with self.subTest(scope=scope), tempfile.TemporaryDirectory() as root:
                source_tree(root)
                del ran[:]
                err = io.StringIO()
                got = cm.run(equivalents(self, ""), ["./p/"], runner, out=io.StringIO(),
                             err=err, root=root, free_bytes=between, cache_bytes=0,
                             scope=scope)
                self.assertEqual((got, ran), (code, started), err.getvalue())
                self.assertIn(f"{floor / 1024**3:.0f} GiB", err.getvalue())

    # VTT-1378
    def test_an_empty_diff_mutates_nothing(self):
        """gremlins reads an empty diff as every line changed, so a package
        with no changed line is never handed to it."""
        for changed in ({}, {"p": {}}, {"p": {"a.go": set()}}, {"q": {"a.go": {10}}}):
            with self.subTest(changed):
                code, out, err, ran = self.gate(equivalents(self, ""), {}, changed)
                self.assertEqual(code, 0, err)
                self.assertEqual(ran, [])
                self.assertIn("nothing was mutated", out)
                self.assertIn(self.COMMIT[:12], out)
                self.assertEqual(err, "")

    def test_a_scoped_run_still_refuses_an_entry_the_tree_refutes(self):
        """The static check reads the tree and no run, so it holds every entry
        (VTT-302): with a package to run, and with none."""
        eq = equivalents(self, entry("p", "a.go:70:1", CB))
        m = {"./p/": self.scoped(killed=[(CB, "a.go:10:5")])}
        for changed in ({"p": {"a.go": {10}}}, {}):
            with self.subTest(changed):
                code, out, err, _ = self.gate(eq, m, changed)
                self.assertEqual(code, 1)
                self.assertIn("COMMENT", err)
                self.assertNotIn("zero unadjudicated survivors", out)


class ScopedStepTest(BranchRepo):
    """The step from the tree to the verdict: changed_lines, then run()."""

    def step(self, mapping=None, eq=None, free_bytes=500 * 1024**3):
        ran = []

        def runner(pkg):
            ran.append(pkg)
            return (mapping or {})[pkg]

        out, err = io.StringIO(), io.StringIO()
        code = cm.run(eq or equivalents(self, ""), self.PACKAGES, runner, out=out, err=err,
                      root=self.repo, free_bytes=free_bytes, cache_bytes=0,
                      scope=self.changed())
        return code, out.getvalue(), err.getvalue(), ran

    # VTT-1378
    def test_a_branch_that_changed_no_gated_go_mutates_nothing(self):
        """The branch changed a test, a document and Go that nothing gates."""
        self.add_line("p/a_test.go")
        self.add_line("loose/l.go")
        self.write("docs/note.md", "a note\n")
        self.commit("on the branch")
        code, out, err, ran = self.step()
        self.assertEqual(code, 0, err)
        self.assertEqual(ran, [], "no gremlins run is started")
        [line] = [l for l in out.splitlines() if "nothing was mutated" in l]
        self.assertIn(self.base[:12], line)
        self.assertIn("origin/main", line)
        self.assertIn("no line of gated, non-test Go was added or changed", line)

    # VTT-1378
    def test_a_branch_that_only_removed_lines_mutates_nothing(self):
        self.write("p/a.go", "package p\n\n")
        self.commit("a line removed")
        self.assertEqual(self.changed(), (self.base, {}))
        code, out, err, ran = self.step()
        self.assertEqual((code, ran), (0, []), err)
        self.assertIn("nothing was mutated", out)

    # VTT-1378
    def test_a_step_that_mutates_nothing_and_fails_still_names_its_commit(self):
        """A refuted entry fails the step: no run is started, the commit is
        named and no survivor is reported."""
        refuted = equivalents(self, entry("p", "a.go:70:1", CB))
        code, out, err, ran = self.step(eq=refuted)
        self.assertEqual((code, ran), (1, []))
        [line] = [l for l in out.splitlines() if "nothing was mutated" in l]
        self.assertIn(self.base[:12], line)
        self.assertNotIn("LIVED", out + err)
        self.assertNotIn("survivor(s)", out + err)

    # VTT-1387
    def test_a_step_that_mutates_nothing_asks_nothing_of_the_disk(self):
        """No run starts, so no disk is spent: under the floor, under the
        warning mark and with the free space unreadable, the step passes and
        says nothing of the disk."""
        def unreadable(path):
            raise AssertionError(f"the free space of {path} was read")

        real, cm._free = cm._free, unreadable
        self.addCleanup(setattr, cm, "_free", real)
        between = (cm.MIN_FREE_BYTES + cm.CACHE_WARN_FREE_BYTES) // 2
        for free_bytes in (3 * 1024**3, between, None):
            with self.subTest(free_bytes):
                code, out, err, ran = self.step(free_bytes=free_bytes)
                self.assertEqual((code, ran, err), (0, [], ""))
                self.assertIn("nothing was mutated", out)

    def test_a_step_that_mutates_a_line_is_held_to_the_disk(self):
        self.add_line("p/a.go")
        self.commit("a gated line")
        between = (cm.MIN_FREE_BYTES + cm.CACHE_WARN_FREE_BYTES) // 2
        m = {"./p/": gremlins_output()}
        code, _, err, ran = self.step(m, free_bytes=3 * 1024**3)
        self.assertEqual((code, ran), (1, []))
        self.assertIn("needs at least", err)
        code, _, err, ran = self.step(m, free_bytes=between)
        self.assertEqual(ran, ["./p/"])
        self.assertIn("this is a warning, not a floor", err)

    # VTT-1377
    def test_a_branch_that_changed_one_package_has_only_that_package_run(self):
        self.add_line("q/b.go")
        m = {"./q/": gremlins_output(killed=0, killed_locs=[("ARITHMETIC_BASE", "b.go:4:15")])}
        code, out, err, ran = self.step(m)
        self.assertEqual(code, 0, err)
        self.assertEqual(ran, ["./q/"])


class PrivateCacheTest(unittest.TestCase):
    """Each gremlins run compiles into a build cache of its own, filled before
    gremlins starts and removed when it ends."""

    def setUp(self):
        parent = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, parent, True)
        self.cache = os.path.join(parent, "cache")
        self.events = []

    def warm(self, pkg, cache):
        self.events.append(("warm", pkg, cache, sorted(os.listdir(cache))))
        with open(os.path.join(cache, "compiled"), "w") as fh:
            fh.write("x")

    def start(self, pkg, cache):
        self.events.append(("start", pkg, cache, sorted(os.listdir(cache))))
        return "gremlins' output"

    def test_a_run_gets_a_prewarmed_cache_that_is_gone_afterwards(self):
        got = cm.run_in_private_cache("./p/", self.start, self.warm, self.cache)
        self.assertEqual(got, "gremlins' output")
        self.assertEqual(self.events, [("warm", "./p/", self.cache, []),
                                       ("start", "./p/", self.cache, ["compiled"])])
        self.assertFalse(os.path.exists(self.cache))

    def test_the_cache_is_gone_when_the_run_raises(self):
        def dies(pkg, cache):
            raise RuntimeError("killed")

        for start, warm in ((dies, self.warm), (self.start, dies)):
            with self.subTest(start=start.__name__, warm=warm.__name__):
                with self.assertRaises(RuntimeError):
                    cm.run_in_private_cache("./p/", start, warm, self.cache)
                self.assertFalse(os.path.exists(self.cache))

    def test_a_leftover_from_a_killed_run_is_removed_at_the_start(self):
        os.makedirs(os.path.join(self.cache, "left", "over"))
        cm.run_in_private_cache("./p/", self.start, self.warm, self.cache)
        self.assertEqual(self.events[0], ("warm", "./p/", self.cache, []))

    def test_the_prewarm_compiles_the_tests_gremlins_times_and_runs_none(self):
        self.assertEqual(cm.prewarm_args("./internal/rules/"),
                         ["go", "test", "-cover", "-run", "^$", "./internal/rules/..."])

    def test_a_prewarm_that_fails_is_no_run(self):
        calls = []

        def execute(argv, directory, env):
            calls.append((argv, directory, env.get("GOCACHE")))
            return 1, "does not compile"

        with self.assertRaises(cm.EquivalentsError) as refused:
            cm.prewarm("./p/", "/cache", root="/repo", execute=execute)
        self.assertIn("does not compile", str(refused.exception))
        self.assertEqual(calls, [(cm.prewarm_args("./p/"), "/repo", "/cache")])

    def test_one_work_tree_has_one_cache_directory_and_two_have_two(self):
        with tempfile.TemporaryDirectory() as a, tempfile.TemporaryDirectory() as b:
            self.assertEqual(cm.private_cache_dir(a), cm.private_cache_dir(os.path.join(a, ".")))
            self.assertNotEqual(cm.private_cache_dir(a), cm.private_cache_dir(b))
            self.assertEqual(os.path.dirname(cm.private_cache_dir(a)), tempfile.gettempdir())

    def run_gremlins(self, base):
        """start_gremlins with every program replaced; what gremlins was
        started with, and what it answered."""
        started = []

        def execute(argv, directory, env):
            started.append((argv, directory, env, os.path.isdir(env["GOCACHE"])))
            return 0, "gremlins' output"

        with tempfile.TemporaryDirectory() as root:
            got = cm.start_gremlins("./p/", base=base, root=root, execute=execute,
                                    warm=lambda pkg, cache, root: self.warm(pkg, cache),
                                    binary=lambda root: "/bin/gremlins")
            [(argv, directory, env, stood)] = started
            self.assertEqual(env["GOCACHE"], cm.private_cache_dir(root))
            self.assertTrue(stood, "the cache stands while gremlins runs")
            self.assertFalse(os.path.exists(env["GOCACHE"]))
            self.assertEqual(self.events[0][:2], ("warm", "./p/"))
            return got, argv, os.path.relpath(directory, root), env

    def test_a_whole_run_is_started_in_its_private_cache(self):
        got, argv, directory, env = self.run_gremlins(None)
        self.assertEqual(got, "gremlins' output")
        self.assertEqual(argv, ["/bin/gremlins"] + cm.gremlins_args("./p/"))
        self.assertEqual(directory, ".")
        self.assertNotIn("GIT_CONFIG_KEY_0", {k for k in env if k not in os.environ})

    # VTT-1377
    def test_a_scoped_run_is_started_in_its_private_cache(self):
        got, argv, directory, env = self.run_gremlins("origin/main")
        self.assertEqual(got, "gremlins' output")
        self.assertEqual(argv, ["/bin/gremlins"] + cm.gremlins_args("./p/", base="origin/main"))
        self.assertEqual(directory, "p")
        self.assertIn("diff.relative", [v for k, v in env.items() if k.startswith("GIT_CONFIG_KEY_")])

    def test_the_two_runners_differ_by_the_base_alone(self):
        asked = []
        real, cm.start_gremlins = cm.start_gremlins, lambda pkg, **kw: asked.append((pkg, kw))
        try:
            cm.default_runner("./p/")
            cm.scoped_runner("./p/")
        finally:
            cm.start_gremlins = real
        self.assertEqual(asked, [("./p/", {}), ("./p/", {"base": "origin/main"})])


class WholeRunTest(unittest.TestCase):
    """What only the whole run refuses, and what the disk lines say."""

    def gate(self, mapping, **kw):
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as root:
            source_tree(root)
            kw.setdefault("free_bytes", 500 * 1024**3)
            code = cm.run(equivalents(self, ""), ["./p/"], runner_for(mapping), out=out, err=err,
                          root=root, cache_bytes=kw.pop("cache_bytes", 0), **kw)
        return code, out.getvalue(), err.getvalue()

    # VTT-1383
    def test_a_whole_run_in_which_a_mutant_was_skipped_fails(self):
        """A `GREMLINS_UNLEASH_DIFF` in the environment, or a `.gremlins.yaml`
        up the tree, scopes a run nobody asked to scope."""
        m = {"./p/": gremlins_output(skipped=[(CB, "a.go:10:5"), (CB, "a.go:11:5")])}
        code, out, err = self.gate(m)
        self.assertEqual(code, 1)
        self.assertIn("skipped 2 mutant(s)", err)
        self.assertIn("a.go:10:5", err)
        self.assertIn("GREMLINS_UNLEASH_DIFF", err)
        self.assertNotIn("zero unadjudicated survivors", out)

    def figures(self, text):
        return re.findall(r"\d+(?:\.\d+)?", text.replace(tempfile.gettempdir(), ""))

    def test_the_refusal_holds_no_figure_but_the_two_it_computes(self):
        code, _, err = self.gate({}, free_bytes=3 * 1024**3)
        self.assertEqual(code, 1)
        self.assertEqual(self.figures(err), ["3.0", "24"])

    def test_the_warning_holds_no_figure_but_those_it_computes(self):
        code, _, err = self.gate({}, free_bytes=30 * 1024**3, cache_bytes=37 * 1024**3)
        self.assertEqual(code, 0, err)
        self.assertEqual(self.figures(err), ["30.0", "24", "37.0"])


class StampTest(unittest.TestCase):
    """The whole run's stamp, and the line the run over changed lines prints
    from it."""

    MEASURED = "abc123" + "7" * 34
    COMPARED = "c0ffee" + "5" * 34
    HEAD = "0dd0dd" + "9" * 34

    def setUp(self):
        self.root = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.root, True)
        source_tree(self.root)
        self.stamp = os.path.join(self.root, "reports", "mutation-whole-run.json")

    def run_gate(self, mapping=None, text="", clean=True, **kw):
        out, err = io.StringIO(), io.StringIO()
        kw.setdefault("free_bytes", 500 * 1024**3)
        code = cm.run(equivalents(self, text), kw.pop("packages", ["./p/"]),
                      runner_for(mapping or {}), out=out, err=err, root=self.root,
                      cache_bytes=0, stamp_path=self.stamp,
                      state_of=lambda root: (self.HEAD, clean), **kw)
        return code, out.getvalue(), err.getvalue()

    def scoped(self, changed=None, **kw):
        return self.run_gate(scope=(self.COMPARED, changed or {}), **kw)

    def stamped(self):
        with open(self.stamp, encoding="utf-8") as fh:
            return json.load(fh)

    def write_stamp(self, text):
        os.makedirs(os.path.dirname(self.stamp), exist_ok=True)
        with open(self.stamp, "w", encoding="utf-8") as fh:
            fh.write(text)

    def test_a_whole_run_stamps_the_commit_it_began_on(self):
        code, _, err = self.run_gate()
        self.assertEqual(code, 0, err)
        self.assertEqual(self.stamped(), {"commit": self.HEAD, "clean": True, "passed": True})
        self.assertEqual(os.listdir(os.path.dirname(self.stamp)), ["mutation-whole-run.json"])

    def test_a_whole_run_that_ends_red_stamps_that_it_failed(self):
        m = {"./p/": gremlins_output((CB, "a.go:10:5"))}
        code, _, _ = self.run_gate(m, clean=False)
        self.assertEqual(code, 1)
        self.assertEqual(self.stamped(), {"commit": self.HEAD, "clean": False, "passed": False})

    # VTT-1385
    def test_a_whole_run_that_was_refused_or_not_completed_writes_no_stamp(self):
        skipped = gremlins_output(skipped=[(CB, "a.go:10:5")])
        refusals = {
            "too little disk": dict(free_bytes=3 * 1024**3),
            "an equivalents file that does not parse": dict(text="p  a.go\n"),
            "gremlins died in the second package": dict(
                mapping={"./q/": "panic: something broke"}, packages=["./p/", "./q/"]),
            "gremlins skipped a mutant in the second package": dict(
                mapping={"./q/": skipped}, packages=["./p/", "./q/"]),
        }
        for why, kw in refusals.items():
            with self.subTest(why):
                code, _, _ = self.run_gate(**kw)
                self.assertEqual(code, 1)
                self.assertFalse(os.path.exists(self.stamp))
        self.write_stamp('{"commit": "%s", "clean": true, "passed": true}' % self.MEASURED)
        self.run_gate(free_bytes=3 * 1024**3)
        self.assertEqual(self.stamped()["commit"], self.MEASURED, "the stamp before it stands")

    def test_a_whole_run_that_cannot_name_its_commit_is_refused_before_it_runs(self):
        ran = []
        out, err = io.StringIO(), io.StringIO()
        code = cm.run(equivalents(self, ""), ["./p/"], lambda pkg: ran.append(pkg), out=out,
                      err=err, root=self.root, free_bytes=500 * 1024**3, cache_bytes=0,
                      stamp_path=self.stamp, state_of=lambda root: None)
        self.assertEqual((code, ran), (1, []))
        self.assertFalse(os.path.exists(self.stamp))

    def test_the_run_over_changed_lines_writes_no_stamp(self):
        code, _, err = self.scoped()
        self.assertEqual(code, 0, err)
        self.assertFalse(os.path.exists(self.stamp))

    def last_whole_run(self, out):
        [line] = [l for l in out.splitlines() if "whole run" in l]
        return line

    # VTT-1384
    def test_the_step_names_the_commit_the_last_whole_run_measured(self):
        self.write_stamp('{"commit": "%s", "clean": true, "passed": true}' % self.MEASURED)
        code, out, err = self.scoped()
        self.assertEqual(code, 0, err)
        line = self.last_whole_run(out)
        self.assertIn(self.MEASURED[:12], line)
        self.assertNotIn(self.HEAD[:12], out)
        self.assertNotIn(self.COMPARED[:12], line)
        self.assertNotIn("uncommitted", line)
        self.assertNotIn("failed", line)

    # VTT-1384
    def test_the_step_names_the_stamp_whatever_its_own_verdict(self):
        self.write_stamp('{"commit": "%s", "clean": true, "passed": true}' % self.MEASURED)
        m = {"./p/": gremlins_output((CB, "a.go:10:5"), killed=0)}
        code, out, _ = self.scoped({"p": {"a.go": {10}}}, mapping=m)
        self.assertEqual(code, 1)
        self.assertIn(self.MEASURED[:12], self.last_whole_run(out))

    # VTT-1384
    def test_a_stamp_from_a_changed_tree_or_a_failed_run_says_so_and_passes(self):
        self.write_stamp('{"commit": "%s", "clean": false, "passed": false}' % self.MEASURED)
        code, out, err = self.scoped()
        self.assertEqual(code, 0, err)
        line = self.last_whole_run(out)
        self.assertIn(self.MEASURED[:12], line)
        self.assertIn("on a tree with uncommitted changes", line)
        self.assertIn("and failed", line)

    # VTT-1384
    def test_no_stamp_says_no_whole_run_has_been_made_and_passes(self):
        code, out, err = self.scoped()
        self.assertEqual(code, 0, err)
        self.assertIn("no whole run has been made in this work tree", self.last_whole_run(out))

    # VTT-1384
    def test_a_stamp_that_cannot_be_read_says_so_and_passes(self):
        for text in ("{not json", "[]", '{"clean": true, "passed": true}',
                     '{"commit": 7, "clean": true, "passed": true}',
                     '{"commit": "%s"}' % self.MEASURED):
            with self.subTest(text):
                self.write_stamp(text)
                code, out, err = self.scoped()
                self.assertEqual(code, 0, err)
                self.assertIn("cannot be read", self.last_whole_run(out))

    def test_the_stamp_the_whole_run_writes_is_the_one_the_step_reads(self):
        self.run_gate(clean=False)
        _, out, _ = self.scoped()
        line = self.last_whole_run(out)
        self.assertIn(self.HEAD[:12], line)
        self.assertIn("on a tree with uncommitted changes", line)
        self.assertNotIn("failed", line)

    def test_tree_state_reads_the_commit_and_whether_anything_differs(self):
        self.assertIsNone(cm.tree_state(self.root), "no repository, no answer")
        git(self.root, "init", "-q")
        git(self.root, "config", "user.email", "t@example.com")
        git(self.root, "config", "user.name", "t")
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "-m", "base")
        head = git(self.root, "rev-parse", "HEAD")
        self.assertEqual(cm.tree_state(self.root), (head, True))
        with open(os.path.join(self.root, "untracked.txt"), "w") as fh:
            fh.write("x")
        self.assertEqual(cm.tree_state(self.root), (head, False))

    def test_the_bytecode_python_leaves_behind_is_no_uncommitted_change(self):
        """`task check:mutation:full` runs this file before the whole run, and
        python can leave tools/__pycache__ untracked beside it."""
        git(self.root, "init", "-q")
        git(self.root, "config", "user.email", "t@example.com")
        git(self.root, "config", "user.name", "t")
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "-m", "base")
        head = git(self.root, "rev-parse", "HEAD")
        for held in ("tools/__pycache__", "tools/deep/__pycache__"):
            os.makedirs(os.path.join(self.root, held))
            with open(os.path.join(self.root, held, "m.cpython-312.pyc"), "w") as fh:
                fh.write("x")
        self.assertEqual(cm.tree_state(self.root), (head, True))
        with open(os.path.join(self.root, "__pycache__"), "w") as fh:
            fh.write("x")
        self.assertEqual(cm.tree_state(self.root), (head, False),
                         "a file of that name is in no such directory, so it counts")


class CommandLineTest(unittest.TestCase):
    """The command line names one of the two runs (VTT-1386)."""

    def main(self, *args, scope=("c0ffee", {})):
        """main() with run and changed_lines replaced; (code, stderr, calls)."""
        calls = []

        def changed_lines():
            if isinstance(scope, Exception):
                raise scope
            return scope

        def run(path, **kw):
            calls.append((path, kw))
            return 0

        err = io.StringIO()
        real = cm.run, cm.changed_lines
        cm.run, cm.changed_lines = run, changed_lines
        try:
            with contextlib.redirect_stderr(err):
                code = cm.main(["check-mutation.py", *args])
        finally:
            cm.run, cm.changed_lines = real
        return code, err.getvalue(), calls

    # VTT-1386
    def test_a_command_line_that_names_no_run_is_refused(self):
        for args in (("eq.txt",), (), ("changed",), ("whole",), ("both", "eq.txt"),
                     ("eq.txt", "changed"), ("changed", "whole", "eq.txt")):
            with self.subTest(args):
                code, err, calls = self.main(*args)
                self.assertEqual(code, 2)
                self.assertEqual(calls, [])
                self.assertIn("changed", err)
                self.assertIn("whole", err)

    # VTT-1386
    def test_whole_starts_the_whole_run_and_stamps_it(self):
        code, _, calls = self.main("whole", "eq.txt")
        self.assertEqual(code, 0)
        self.assertEqual(calls, [("eq.txt", {"stamp_path": cm.STAMP_PATH})])
        self.assertEqual(cm.STAMP_PATH, os.path.join("reports", "mutation-whole-run.json"))

    # VTT-1386
    def test_changed_starts_the_run_over_the_lines_the_branch_changed(self):
        code, _, calls = self.main("changed", "eq.txt")
        self.assertEqual(code, 0)
        self.assertEqual(calls, [("eq.txt", {"runner": cm.scoped_runner,
                                             "scope": ("c0ffee", {}),
                                             "stamp_path": cm.STAMP_PATH})])

    # VTT-1381
    def test_changed_lines_that_are_not_known_fail_the_step(self):
        code, err, calls = self.main("changed", "eq.txt",
                                     scope=cm.EquivalentsError("origin/main does not resolve"))
        self.assertEqual(code, 1)
        self.assertEqual(calls, [])
        self.assertIn("check:mutation: origin/main does not resolve", err)

    def test_the_stamp_lies_under_a_directory_git_ignores(self):
        repo = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        ignored = subprocess.run(["git", "-C", repo, "check-ignore", "-q", cm.STAMP_PATH])
        self.assertEqual(ignored.returncode, 0)


def dry(target):
    """What `task --dry <target>` prints in the repository; it runs nothing."""
    repo = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    if shutil.which("task") is None:
        raise AssertionError("task is not on PATH; the Taskfile cannot be read")
    done = subprocess.run(["task", "--dry", target], capture_output=True, text=True, cwd=repo)
    if done.returncode != 0:
        raise AssertionError(f"task --dry {target} failed:\n{done.stderr}")
    return done.stdout + done.stderr


class TheTaskfile(unittest.TestCase):
    """How `Taskfile.yml` starts the two runs."""

    CHANGED = "python3 tools/check-mutation.py changed tools/mutation-equivalents.txt"
    WHOLE = "python3 tools/check-mutation.py whole tools/mutation-equivalents.txt"
    SELF_TESTS = ("python3 tools/check_mutation_test.py",
                  "python3 tools/check_mutation_qa_test.py")

    # VTT-1382
    def test_task_check_starts_no_whole_run(self):
        out = dry("check")
        self.assertNotIn("check:mutation:full", out)
        self.assertNotIn("check-mutation.py whole", out)
        self.assertNotIn("whole", out)
        self.assertEqual(out.count("check-mutation.py"), 1, "one start of the gate, and it is:")
        self.assertIn(self.CHANGED, out)

    # VTT-1377
    def test_the_step_runs_the_gates_own_tests_and_then_the_changed_lines(self):
        out = dry("check:mutation")
        places = [out.index(cmd) for cmd in self.SELF_TESTS + (self.CHANGED,)]
        self.assertEqual(places, sorted(places))
        self.assertNotIn("check-mutation.py whole", out)

    def test_the_whole_run_is_a_task_of_its_own(self):
        out = dry("check:mutation:full")
        places = [out.index(cmd) for cmd in self.SELF_TESTS + (self.WHOLE,)]
        self.assertEqual(places, sorted(places))
        self.assertNotIn("check-mutation.py changed", out)


class RunLockTest(unittest.TestCase):
    """One mutation run at a time in a work tree: a second would remove the
    build cache the first is compiling into."""

    def setUp(self):
        self.root = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.root, True)
        source_tree(self.root)
        self.cache = cm.private_cache_dir(self.root)
        self.addCleanup(shutil.rmtree, self.cache, True)

    def run_gate(self, runner, **kw):
        out, err = io.StringIO(), io.StringIO()
        args = dict(out=out, err=err, root=self.root, free_bytes=500 * 1024**3,
                    cache_bytes=0)
        args.update(kw)
        code = cm.run(equivalents(self, ""), ["./p/"], runner, **args)
        return code, out.getvalue(), err.getvalue()

    def test_a_second_run_in_the_work_tree_is_refused_and_removes_nothing(self):
        inner, second_ran = [], []

        def first(pkg):
            os.makedirs(os.path.join(self.cache, "being-compiled-into"))
            inner.append(self.run_gate(lambda pkg: second_ran.append(pkg)))
            self.assertTrue(os.path.isdir(os.path.join(self.cache, "being-compiled-into")))
            return gremlins_output()

        code, _, err = self.run_gate(first)
        self.assertEqual(code, 0, err)
        [(code, out, err)] = inner
        self.assertEqual(code, 1)
        self.assertEqual(second_ran, [])
        self.assertEqual(out, "")
        self.assertFalse(os.path.exists(cm.lock_path(self.root)),
                         "the run that held the lock removes its file")
        [line] = err.splitlines()
        self.assertIn("a mutation run is already in progress in this work tree", line)

    def test_a_lock_taken_on_a_file_already_removed_is_not_held(self):
        """The holder removes the file on its way out; a taker that opened it
        before then must not come away with that dead file's lock."""
        path = cm.lock_path(self.root)
        real, opened = open, []

        def opens_then_loses_it(*args):
            handle = real(*args)
            if not opened:
                os.remove(path)
            opened.append(handle)
            return handle

        cm.open = opens_then_loses_it
        try:
            with cm.run_lock(path) as held:
                self.assertTrue(held)
                self.assertEqual(os.fstat(opened[-1].fileno()).st_ino, os.stat(path).st_ino)
        finally:
            del cm.open
        self.assertEqual(len(opened), 2)
        self.assertFalse(os.path.exists(path))

    def test_the_lock_is_released_when_a_run_ends_and_when_it_raises(self):
        def dies(pkg):
            raise RuntimeError("killed")

        self.assertEqual(self.run_gate(runner_for({}))[0], 0)
        self.assertEqual(self.run_gate(runner_for({}))[0], 0)
        with self.assertRaises(RuntimeError):
            self.run_gate(dies)
        code, _, err = self.run_gate(runner_for({}))
        self.assertEqual(code, 0, err)

    def test_a_refused_run_is_followed_by_one_that_runs(self):
        """A run refused for another reason held the lock and let it go."""
        self.assertEqual(self.run_gate(runner_for({}), free_bytes=3 * 1024**3)[0], 1)
        self.assertEqual(self.run_gate(runner_for({}))[0], 0)

    # VTT-1378
    def test_the_step_that_mutates_nothing_passes_while_a_run_is_in_progress(self):
        inner = []

        def first(pkg):
            inner.append(self.run_gate(runner_for({}), scope=("c0ffee" + "5" * 34, {})))
            return gremlins_output()

        self.assertEqual(self.run_gate(first)[0], 0)
        [(code, out, err)] = inner
        self.assertEqual(code, 0, err)
        self.assertIn("nothing was mutated", out)

    def test_the_lock_file_lies_beside_the_cache_never_inside_it(self):
        seen = []

        def runner(pkg):
            seen.append(os.path.exists(cm.lock_path(self.root)))
            return gremlins_output()

        self.run_gate(runner)
        self.assertEqual(seen, [True])
        self.assertFalse(os.path.exists(cm.lock_path(self.root)),
                         "a run leaves no lock file behind it")
        self.assertEqual(os.path.dirname(cm.lock_path(self.root)), os.path.dirname(self.cache))
        self.assertFalse(cm.lock_path(self.root).startswith(self.cache + os.sep))


class GremlinsBinaryTest(unittest.TestCase):
    def resolve(self, execute):
        return cm.gremlins_binary.__wrapped__("/repo", execute=execute)

    def test_the_built_tool_is_read_from_stdout_alone(self):
        """`go` reports a download on stderr and still names the tool."""
        with tempfile.NamedTemporaryFile() as built:
            got = self.resolve(lambda argv, directory, env: (
                0, built.name + "\n", "go: downloading example.com/x v1.0.0\n"))
            self.assertEqual(got, built.name)

    def test_a_tool_go_could_not_name_is_refused(self):
        for answer in ((1, "", "go: no such tool"), (0, "/no/such/gremlins\n", "")):
            with self.subTest(answer):
                with self.assertRaises(cm.EquivalentsError):
                    self.resolve(lambda argv, directory, env: answer)


if __name__ == "__main__":
    unittest.main(verbosity=2)
