#!/usr/bin/env python3
"""Fail on any surviving mutant that has not been adjudicated equivalent.

Why a survivor list rather than gremlins' own --threshold-efficacy
-----------------------------------------------------------------
gremlins gates itself on an efficacy PERCENTAGE, which is a ratio: enough
newly-killed mutants can mask a new survivor. internal/engine at 49 killed /
2 lived is 96.08%; at 100 killed / 3 lived it is 97.1% — a real new gap,
passing a 96.0 floor. The 2026-07-24 mutation audit's own standard was "zero
unadjudicated survivors", and that is what this enforces: every survivor must
be named in tools/mutation-equivalents.txt with a reason, or the gate fails.

Patrik chose this over the toolchain threshold (2026-07-28). The precision is
worth the hand-rolled parsing: a masked survivor is exactly the failure this
gate exists to prevent.

What this deliberately does NOT do
----------------------------------
It does not implement mutation testing or schedule it. gremlins does all of
that. This reads its output and compares one set against another — the part
gremlins has no opinion about. That boundary is deliberate: across five review
rounds of the coverage gate, 8 of 9 defects were in hand-rolled enforcement
code, and the fix was always to delete it in favour of the toolchain. Keep this
file small enough that it cannot hide a bug.

Two runs, and the command line names one
----------------------------------------
`changed` is the step `task check` runs: it judges the mutants on the lines of
gated, non-test Go added or changed since the merge base with origin/main, calls
no adjudication stale, and names the commit the last whole run measured. `whole` judges every
mutant of every gated package, alone calls an adjudication stale, and runs when
the owner asks. tools/mutation-scope.md, "The two runs", says what each sees.

IT READS GO SOURCE, as lines of bytes and nothing more. An adjudication names
the code its mutant sits on, not a line (SPEC-020), so the gate reads the line
gremlins names for each survivor, from the package as it stood when gremlins
started, and compares the trimmed text and the offset in it with each entry's.
Before the run it checks each entry against the tree: its code stands in its
file as often as the entry records, and its offset holds a token its mutator
rewrites. No parser, no AST, no opinion about what the code means.
"""

import collections
import contextlib
import fcntl
import functools
import hashlib
import importlib.util
import json
import os
import re
import shutil
import tempfile
import subprocess
import sys

# The one reader of `git diff` (changed_lines).
_prose_spec = importlib.util.spec_from_file_location(
    "check_new_prose", os.path.join(os.path.dirname(os.path.abspath(__file__)), "check-new-prose.py"))
prose = importlib.util.module_from_spec(_prose_spec)
_prose_spec.loader.exec_module(prose)

# Every package whose mutation run is feasible. This list was ONCE the five
# packages that happened to have been measured while writing the gate — which
# silently dropped internal/campaign, a package the older audit:mutation task
# DID cover and which owns the fold driver, undo, and the poison contract.
# Gating it immediately found three real survivors in c.head's batch
# arithmetic. A gate scoped to what its author touched is not a gate.
#
# internal/harness is STILL excluded, and the reason has changed twice. Keep
# the history, because each version was true when written and each was
# superseded by doing the work rather than by argument.
#
#  1. "Fixed sleeps cost ~70s PER MUTANT, so a run is hours." VOID since
#     2026-07-29: the tests moved into testing/synctest bubbles, the suite
#     went 51s -> 0.7s, and a full run is under four minutes.
#  2. "29 unadjudicated survivors." Worked down to 2 across five passes.
#  3. The actual blocker now: the last real survivor is soak.go:271's
#     CONDITIONALS_NEGATION, which removes a guard that exists to close a
#     RACE — the "has every participant drained the last accepted event"
#     wait before a denial snapshot. A test CAN detect its removal (see
#     TestSoakSlowBroadcastIsNotMistakenForALeak, which delays the fan-out to
#     force the ordering) but only ~60% of the time, measured over repeated
#     runs. The test is stable on correct code, 8/8; it is the DETECTION that
#     is probabilistic.
#
# That is the honest shape of it: synctest made mutation testing feasible
# here, and the same fake clock makes race-guard mutants nondeterministic to
# kill, because "all goroutines durably blocked" erases the very interleaving
# the guard defends against. Gating on a ~60% kill would hand this repo a
# flaky gate, which is the failure mode every other gate here was built to
# avoid. soak.go:611 compounds it: it flips between LIVED and TIMED OUT
# across runs, so even an adjudication for it goes stale at random.
#
# Adding harness needs the race guard's effect made deterministic — not more
# survivors killed.
#
# What is NOT here, with measured survivor counts, is published in
# tools/mutation-scope.md — so the narrowness is a number rather than an
# impression. Three packages turned out to be outside this list on 2026-08-04
# with no recorded reason at all. All three -- internal/rules/conformance,
# internal/adventure and internal/rules -- have since been worked to zero
# unadjudicated survivors and gated. NONE remains outside on no argument.
# cmd/vtt is excluded on the record by ADR-010:96-97, and carries a SECOND,
# independent blocker found 2026-08-05: its scenario tests boot against a
# directory whose only entry is a symlink, and gremlins' workdir copy drops
# symlinks silently — see dropped_symlinks() below. Resolving the package name
# does NOT make it gateable; both routes produce the same constant KILLED
# verdict, and its published "no genuine survivors among the 77 evaluated" was
# retracted for exactly that reason.
#
# tools/toolgen was REMOVED from this list on 2026-08-04. It is `package main`
# in a directory not named `main`, which gremlins cannot resolve — see
# unresolvable_packages() below — so every one of its mutants had been scored
# a false kill for as long as it had been gated. Measured by hand in a renamed
# worktree it is genuinely 9 killed / 0 lived, but the gate was not producing
# that answer and a green line that measures nothing is worse than a gap.
PACKAGES = [
    # Ascending by runtime: the gate fails as fast as it can.
    "./internal/identity/",                # ~16s
    "./internal/adventure/conformance/",   # ~19s
    # internal/artlib (art-is-a-flat-library): pure path and format validation
    # over a directory, and the package every art read in the tree goes
    # through -- exactly what a mutation gate is best at, and gated from its
    # FIRST commit rather than after a review found it missing, which is what
    # happened to internal/mapdef below.
    "./internal/artlib/",                  # ~30s
    # internal/campaigncfg (art-is-a-flat-library Task 6): one file reader whose
    # whole body is a chain of decisions about what a hand-written JSON file may
    # and may not say — absent, present-and-broken, a version this server does
    # not understand, a cell size that is not a positive whole number. That is
    # exactly what a mutation gate is best at, and it is gated from its FIRST
    # commit rather than after a review finds it missing, which is what happened
    # to internal/mapdef below.
    "./internal/campaigncfg/",             # ~13s
    # internal/mapdef (maps-as-geometry): the arc's core package, and pure
    # validation logic — exactly what a mutation gate is best at. It was in
    # NEITHER this list nor mutation-scope.md, whose stated job is to publish
    # what sits outside the gate, so it was silently ungated rather than
    # deliberately excluded. Found by the whole-branch review.
    "./internal/mapdef/",
    "./internal/store/",                   # ~33s
    "./internal/engine/",                  # ~38s
    "./internal/rules/conformance/",       # ~48s
    "./internal/gateway/",                 # ~57s
    "./internal/adventure/",               # ~60s
    # internal/perceive: the perception decision, moved out of internal/gateway
    # with its own tests (docs/superpowers/plans/2026-10-15-the-perception-decision-leaves-the-gateway.md).
    # One timeout is expected, a non-terminating objectInSight loop (tools/mutation-scope.md).
    "./internal/perceive/",                # ~87s
    "./internal/campaign/",                # ~91s
    # internal/sight (visibility): pure geometry with no I/O — exactly what a
    # mutation gate is best at, and gated from its FIRST commit. internal/mapdef
    # was in neither this list nor mutation-scope.md, so it shipped silently
    # ungated; adding it later found 13 live mutants and one real bug.
    #
    # 190-335s across runs for only ~106 mutants, which is out of proportion to
    # the package and is worth knowing before anyone tries to speed it up: FOUR
    # of them are INCREMENT_DECREMENT on the grid-walk loop counters and CANNOT
    # TERMINATE, so each burns a full deadline rather than failing. The deadline
    # is baseline x TIMEOUT_COEFFICIENT, so it moves with the suite's own
    # runtime. See tools/mutation-scope.md on why those four, with
    # internal/perceive's one, are the honest cases in this repo for counting a
    # timeout as a detection.
    "./internal/sight/",                   # ~335s, much of it four unkillable timeouts
    "./internal/rules/",                   # ~393s -- the interpreter, 553 mutants
    "./internal/mcp/",                     # ~857s
]

# `LIVED CONDITIONALS_BOUNDARY at apply.go:147:15`
# The floor below which a mutation run must not START. DO NOT lower it to get a
# run through: out of space, gremlins scores mutants it never applied. Its
# measurement is in tools/mutation-scope.md, "What one run costs in DISK".
MIN_FREE_BYTES = 16 * 1024**3

# The floor of a whole run, which takes more than the floor above leaves. DO
# NOT lower it either. Its measurement is in
# docs/reports/2026-12-29-the-go-mutation-gate-judges-what-a-branch-changed.md.
WHOLE_RUN_MIN_FREE_BYTES = 24 * 1024**3

# The step the warning's mark climbs by: tools/mutation-scope.md, "What one run
# costs in DISK".
RUN_COST_BYTES = 8 * 1024**3

# Where the disk gets a WORD, well before either floor gets a veto.
#
# The floor fails closed, but only at a cliff, and by then the volume may be too
# full for Bash itself to work. This is the ramp: the mark stands above both
# floors, so there is time to act while acting is still easy.
#
# TRIGGERED ON FREE SPACE, NOT ON CACHE SIZE, which was a review finding rather
# than the first design. GOCACHE is MACHINE-GLOBAL — every Go project on the box
# shares it — so "the cache is over N GiB" says nothing about whether THIS
# volume is in trouble. A developer with two other Go repos would sit above any
# useful threshold permanently with 100 GiB free, and be told every single run
# to `go clean -cache`, throwing away every project's cache to solve nothing. A
# warning that fires every time is one people learn to scroll past, which costs
# the warning that mattered. Free space is the quantity that actually ran out;
# cache size is a proxy that tracks it only on a small volume.
#
# A run adds nothing to GOCACHE: its tree copies and its build cache both sit
# under the temporary directory (private_cache_dir). GOCACHE's volume is still
# read (_disk_targets), because narrowing the floor is its own decision.
#
# ADVISORY ONLY. It never changes the exit code. Making it refuse would be a new
# gate, and a gate change is its own reviewed decision (CLAUDE.md rule 2).
CACHE_WARN_FREE_BYTES = MIN_FREE_BYTES + 3 * RUN_COST_BYTES


def go_cache():
    """GOCACHE, from the environment or the toolchain.

    Returns "" if the toolchain reports none. RAISES if `go` is not on PATH,
    deliberately: swallowing that would make _disk_targets silently drop GOCACHE
    from the floor's targets, narrowing a gate by accident.
    """
    return os.environ.get("GOCACHE") or subprocess.run(
        ["go", "env", "GOCACHE"], capture_output=True, text=True).stdout.strip()


def cache_size(path):
    """Bytes under path, or None if that cannot be measured.

    Only ever called to enrich a warning that has ALREADY been decided, so None
    costs one clause of a message rather than the message.

    du rather than an os.walk: the build cache holds hundreds of thousands of
    small files. Measured 0.09s at 4.31 GiB warm; ~25s cold on a 450k-file tree.

    THE EXIT STATUS IS NOT CONSULTED, only stdout. Review measured a real
    450k-file cache where du exited 1 over nine unreadable entries while
    printing a perfectly good total, and a file vanishing mid-walk does the
    same — not exotic here, since gopls and any concurrent `go` command write
    and trim this directory continuously. A partial total can only UNDERSTATE,
    so parsing one risks a warning that is too quiet, while discarding it risks
    no warning at all.
    """
    if not path or not os.path.isdir(path):
        return None
    try:
        proc = subprocess.run(["du", "-sk", path], capture_output=True,
                              text=True, timeout=120)
    except (OSError, subprocess.SubprocessError):
        return None
    try:
        return int(proc.stdout.split()[0]) * 1024
    except (IndexError, ValueError):
        return None



# A run that could not APPLY or RESTORE a mutation is not a measurement.
#
# gremlins copies the tree per mutant into $TMPDIR. When the disk filled it
# emitted one of these per mutant, then printed a normal summary and EXITED 0 —
# so the gate produced confident, precise numbers from a run that had measured
# something other than what it claimed.
#
# The two halves fail differently and both are silent:
#   failed to APPLY   — the mutation was never written, so the test ran against
#                       CLEAN SOURCE and the verdict describes unmutated code.
#   failed to RESTORE — the mutation stays in the workdir file, so EVERY
#                       SUBSEQUENT mutant in that run is measured against
#                       already-corrupted source.
#
# Anchored on gremlins' own phrasing rather than on the word ERROR, which a
# package's own tests may legitimately log — a guard that reds the gate on
# those gets weakened, and a weakened gate is how this started.
# gremlins' real shape, read from the source rather than guessed:
#
#   log.Errorf -> eWritef("%s: %s", ...)   -- Writef, NO TRAILING NEWLINE
#   executor.go:178 -> "failed to apply mutation at %s - %s\n\t%v"  -- a TAB
#
# So the cause is tab-indented, and because the error itself never ends a line,
# CONSECUTIVE ERRORS GLUE onto the previous one's cause. A run with 88 failures
# is not 88 tidy lines. An earlier version of this anchored on `^` and looked
# for a `...` continuation — a shape gremlins cannot produce — and matched
# exactly ONE of them, dropping "no space left on device" with it. The phrase
# is the anchor; the line start is not.
# The PHRASE ONLY, so the count is a count. Matching the cause line too made a
# single match swallow the next glued error, and 88 failures reported as 1.
MUTATION_IO_ERROR_RE = re.compile(r"failed to (?:apply|restore) mutation\b")

# Every per-mutant verdict line gremlins prints, cross-checked against the
# summary counts.
#
# WHAT THIS DOES AND DOES NOT CATCH, because the first version of this comment
# claimed the wrong thing. It does NOT catch a disk-exhausted run: the printed
# lines and the summary come from the same slice (engine.go:229), and a mutant
# that failed to apply is dropped from both, so the two agree by construction
# however corrupt the run. The errors above are what catch that.
#
# What it DOES catch is a printed set that no longer matches the counted set —
# output filtering (see --output-statuses, now pinned) and format drift. It is
# the check that would have caught `GREMLINS_UNLEASH_OUTPUT_STATUSES=k`
# silencing every survivor: 74 lines against 75 counted.
MUTANT_LINE_RE = re.compile(
    r"^\s*(KILLED|LIVED|TIMED OUT|NOT COVERED|NOT VIABLE|SKIPPED)\s+(\S+)\s+at\s+(\S+)\s*$",
    re.M)

SUMMARY_COUNTS_RE = re.compile(
    r"^Killed:\s*(\d+),\s*Lived:\s*(\d+),\s*Not covered:\s*(\d+)\s*$"
    r"\s*^Timed out:\s*(\d+),\s*Not viable:\s*(\d+),\s*Skipped:\s*(\d+)\s*$", re.M)

LIVED_RE = re.compile(r"^\s*LIVED\s+(\S+)\s+at\s+(\S+)\s*$")

# `   TIMED OUT CONDITIONALS_NEGATION at server.go:158:9`
TIMED_OUT_RE = re.compile(r"^\s*TIMED OUT\s+(\S+)\s+at\s+(\S+)\s*$")

# `Timed out: 58, Not viable: 0, Skipped: 0`
TIMEOUT_RE = re.compile(r"^Timed out:\s*(\d+)", re.M)
KILLED_RE = re.compile(r"^Killed:\s*(\d+),\s*Lived:\s*(\d+)", re.M)

# A timed-out mutant is one gremlins abandoned because the suite ran too long
# under it. Patrik's ruling (2026-07-28): count those as detections rather than
# failing the gate on them, since in this codebase they are overwhelmingly
# mutants that hang a socket or a wait.
#
# BUT THEY ARE NOT RELIABLY DETECTIONS, and an earlier version of this comment
# claimed they were ("the suite did not pass"). A review disproved it with a
# working counterexample: a lenient assertion over a value whose upper bound
# the mutation removes —
#
#     if d > ceiling { d = ceiling }   // mutate away the clamp
#     time.Sleep(d)                    // now sleeps 60s
#     ... test asserts only `got >= 0` ...
#
# gremlins reports TIMED OUT; applying that same mutation by hand, the suite
# PASSES in 60s. The mutant genuinely survives and this gate would score it as
# detected. The shape is not exotic — deadlines, backoffs and handshake
# timeouts are exactly what the gated packages are full of.
#
# So every timed-out mutant is PRINTED with its location. They are not failures
# per the ruling, but they are the set this gate did not actually measure, and
# discarding them is how a survivor disappears silently. gremlins names each
# one; there is no excuse for the gate to know less than its own input.
#
# The cap is the second guard. Counting timeouts as kills inverts into the
# failure observed here first: two goroutine-waiting tests took internal/mcp
# from 57 killed / 8 lived / 0 timed out to 6 / 0 / 58, with gremlins still
# printing "Test efficacy: 100.00%" (it computes killed/(killed+lived) and
# ignores timeouts). Scoring that as perfect would be worse than useless.
# Measured proportions, two orders apart:
#     mcp (broken)   58 of 64 timed out = 91%
#     gateway         6 of 33 timed out = 18%
#     mcp (fixed)     0 of 64 timed out =  0%
# A MAJORITY fails as an unusable measurement. The denominator is
# killed+lived+timed_out; "not covered" mutants are excluded by definition,
# since no test reaches them. Exactly 50% is treated as acceptable — the
# boundary is pinned by test, not left to the reader.
MAX_TIMEOUT_FRACTION = 0.50


class EquivalentsError(Exception):
    pass


# An adjudication names the code it excuses, never its line (SPEC-020):
#
#     <package>  <file>  <MUTATOR>  offset=<n>  nth=<n>  copies=<n>
#         code: <the line the mutant sits on, trimmed>
#         <reason>
#
# `offset` is gremlins' byte column less the line's indentation, so a line that
# moves or is re-indented keeps its entry and a line that is edited loses it.
# `copies` is how many lines of the file hold that code, and `nth` which of them
# the entry names, counted from the top: an entry on one copy never excuses a
# mutant on another.
Entry = collections.namedtuple("Entry", "package file mutator offset nth copies code reason")

# The reason the gate prints under a ready entry. Refused as a reason: pasted
# unedited, it would excuse a mutant nobody judged.
PLACEHOLDER = "<the observable that makes it equivalent>"


def entry_key(e):
    return (e.package, e.file, e.mutator, e.offset, e.nth, e.code)


def describe(e):
    return f"{e.package} {e.file} {e.mutator} offset={e.offset} nth={e.nth} on `{e.code}`"


def read_equivalents(path):
    """[Entry], in file order.

    A line whose FIRST character is `#` is a comment; a `#` anywhere else is
    text. Under each entry come its code line and its reason, both required:
    an equivalence claim without a stated observable is the shape that
    produced two wrong adjudications on 2026-07-27.
    """
    want = "want '<package>  <file>  <MUTATOR>  offset=<n>  nth=<n>  copies=<n>', each <n> at least 1"
    entries, head, code = [], None, None
    with open(path) as fh:
        for lineno, raw in enumerate(fh, 1):
            line = raw.rstrip("\r\n")
            if not line.strip() or line.startswith("#"):
                continue
            if line[0].isspace():
                text = line.strip()
                if head is None:
                    raise EquivalentsError(f"{path}:{lineno}: an indented line with no entry above it")
                if code is None:
                    # Trimmed as the gate trims source (INDENT), so a printed
                    # entry pasted back names the same code.
                    text = line.lstrip(" \t").rstrip(" \t\r")
                    if not text.startswith("code: "):
                        raise EquivalentsError(
                            f"{path}:{lineno}: entry {head[1]} {head[2]} has no code line — the "
                            f"first line under an entry is `code: <the line its mutant sits on, "
                            f"trimmed>`")
                    code = text[len("code: "):]
                    continue
                if text == PLACEHOLDER:
                    raise EquivalentsError(
                        f"{path}:{lineno}: entry {head[1]} {head[2]} has the printed placeholder for "
                        f"its reason — state the observable that makes it equivalent, or write the "
                        f"test instead")
                entries.append(Entry(*head, code, text))
                head, code = None, None
                continue
            if head is not None:
                raise EquivalentsError(_unfinished(path, lineno, head, code))
            parts = line.split()
            try:
                if len(parts) != 6 or [x.split("=")[0] for x in parts[3:]] != ["offset", "nth", "copies"]:
                    raise ValueError
                offset, nth, copies = (int(x.split("=", 1)[1]) for x in parts[3:])
                if min(offset, nth, copies) < 1:
                    raise ValueError
            except ValueError:
                raise EquivalentsError(f"{path}:{lineno}: {want}, got {line.strip()!r}") from None
            if parts[0] != _norm_pkg(parts[0]):
                raise EquivalentsError(
                    f"{path}:{lineno}: write the package as survivors carry it, "
                    f"{_norm_pkg(parts[0])!r}, not {parts[0]!r}: as written it matches nothing")
            head = (parts[0], parts[1], parts[2], offset, nth, copies)
    if head is not None:
        raise EquivalentsError(_unfinished(path, "end of file", head, code))
    return entries


def _unfinished(path, where, head, code):
    if code is None:
        return (f"{path}:{where}: entry {head[1]} {head[2]} has no code line — the first line "
                f"under an entry is `code: <the line its mutant sits on, trimmed>`")
    return (f"{path}:{where}: entry {head[1]} {head[2]} has no reason line — state the observable "
            f"that makes it equivalent, or write the test instead")


def _norm_pkg(name):
    """A package as survivors carry it: `internal/x`, never `./internal/x/`."""
    return name.strip("./").rstrip("/")


# The operators each mutator rewrites. An entry whose offset holds none of its
# mutator's tokens names no mutant gremlins makes, so it could only go stale.
#
# token_at is a byte match with no parser behind it: the `<` of a `<-` passes as
# CONDITIONALS_BOUNDARY, and a pointer `*` as ARITHMETIC_BASE. This catches the
# common mistake, not every one.
#
# gremlins' columns are 1-BASED BYTE OFFSETS, and Go source is TAB-indented: a
# tab is one byte, never a tab stop.
MUTATOR_TOKENS = {
    "CONDITIONALS_BOUNDARY": ("<=", ">=", "<", ">"),
    "CONDITIONALS_NEGATION": ("==", "!=", "<=", ">=", "<", ">"),
    "ARITHMETIC_BASE": ("+", "-", "*", "/", "%"),
    "INCREMENT_DECREMENT": ("++", "--"),
    "INVERT_NEGATIVES": ("-",),
    "INVERT_LOGICAL": ("&&", "||"),
}

# `//`, `/*`, and a line whose first non-space is `*` — the middle of a block
# comment. Test the third: a check of `//` alone misses `/**` and its
# continuation lines.
COMMENT_PREFIXES = (b"//", b"/*", b"*")

INDENT = b" \t\r"


def trimmed(raw):
    """(code, width of the indentation) of one source line, in bytes."""
    return raw.strip(INDENT), len(raw) - len(raw.lstrip(INDENT))


def token_at(line, col, tokens):
    """The longest of `tokens` starting at 1-based BYTE column `col`, or "".

    Longest-first so `<=` is not read as a bare `<`: they are different
    mutations.
    """
    if col < 1 or col > len(line):
        return ""
    tail = line[col - 1:]
    for tok in sorted(tokens, key=len, reverse=True):
        if tail.startswith(tok.encode()):
            return tok
    return ""


def package_source(root, pkg):
    """{file: [line bytes]} for the .go files under the package's directory as
    they stand now, each named by its path relative to the package, since
    gremlins recurses into ungated subdirectories and names their files so.

    Read BEFORE gremlins runs: its positions name the source it mutated, and the
    tree can be edited while it runs (VTT-303).
    """
    d = os.path.join(root, _norm_pkg(pkg))
    source = {}
    for dirpath, _, names in os.walk(d):
        for name in names:
            if name.endswith(".go"):
                path = os.path.join(dirpath, name)
                try:
                    with open(path, "rb") as fh:
                        source[os.path.relpath(path, d).replace(os.sep, "/")] = fh.read().split(b"\n")
                except OSError:
                    pass
    return source


def resolve(source, name, location, mutator):
    """The key of the mutant gremlins names at `file:line:col`, or None when its
    line cannot be read from `source` or its column falls outside the code."""
    parts = location.rsplit(":", 2)
    if len(parts) != 3:
        return None
    file_, line, col = parts
    try:
        line, col = int(line), int(col)
    except ValueError:
        return None
    lines = source.get(file_)
    if lines is None or not 1 <= line <= len(lines):
        return None
    code, indent = trimmed(lines[line - 1])
    try:
        text = code.decode("utf-8")
    except UnicodeDecodeError:
        return None
    if not text or not 1 <= col - indent <= len(code):
        return None
    nth = sum(1 for raw in lines[:line] if trimmed(raw)[0] == code)
    return (name, file_, mutator, col - indent, nth, text)


def copies_in(source, file_, code):
    """How many lines of `file_` in `source` hold `code`."""
    want = code.encode("utf-8")
    return sum(1 for raw in source.get(file_, ()) if trimmed(raw)[0] == want)


def entry_faults(entries, root="."):
    """[(Entry, fault)] for every entry the tree refutes, read from the tree alone.

    Refused: a file that cannot be read; code that stands in its file a number
    of times other than `copies` (VTT-302); an `nth` above `copies`; two
    entries for one key; code that is a comment; an offset holding no token its
    mutator rewrites; a mutator this check cannot place (fail closed).
    """
    sharing = collections.Counter(entry_key(e) for e in entries)
    files = {}
    bad = []
    for e in entries:
        path = os.path.join(root, e.package, e.file)
        if path not in files:
            try:
                with open(path, "rb") as fh:
                    files[path] = [trimmed(raw)[0] for raw in fh.read().split(b"\n")]
            except OSError:
                files[path] = None
        fault = _entry_fault(e, path, files[path], sharing[entry_key(e)])
        if fault:
            bad.append((e, fault))
    return bad


def _entry_fault(e, path, lines, sharing):
    if lines is None:
        return f"{path} cannot be read"
    code = e.code.encode("utf-8")
    n = lines.count(code)
    if n != e.copies:
        return f"`{e.code}` stands {n} time(s) in {path}, and the entry records copies={e.copies}"
    if e.nth > e.copies:
        return f"it names copy nth={e.nth} of code that stands {e.copies} time(s) in {path}"
    if sharing > 1:
        return (f"{sharing} entries name this code, copy, mutator and offset, and one mutant can "
                f"be excused only once")
    if code.startswith(COMMENT_PREFIXES):
        return "its code is a COMMENT, and gremlins generates no mutant on one"
    tokens = MUTATOR_TOKENS.get(e.mutator)
    if tokens is None:
        return (f"{e.mutator} has no entry in MUTATOR_TOKENS, so this check cannot say which token "
                f"it applies to and is not checking this entry at all. Add it with the operators "
                f"gremlins rewrites for it")
    if not token_at(code, e.offset, tokens):
        got = code[e.offset - 1:e.offset + 7].decode("utf-8", "replace") if e.offset <= len(code) else ""
        return (f"offset {e.offset} of {e.code!r} holds {got!r}, and {e.mutator} applies only to "
                f"{' '.join(tokens)}")
    return ""


def claims(entries, survivors, timed_out):
    """(claimed, unadjudicated, stale): entries matched to live mutants by key
    (SPEC-020).

    `survivors` and `timed_out` are [(key, mutant)], `mutant` being however the
    caller names one. Per key, survivors are claimed first and one per entry
    (VTT-300), in the order given; entries left over claim timed-out mutants,
    since a timeout is a detection and not an evaluation; entries left after
    that are stale (VTT-1376). `unadjudicated` is [(key, mutant)].
    """
    groups = collections.defaultdict(lambda: ([], [], []))
    for e in entries:
        groups[entry_key(e)][0].append(e)
    for key, mutant in survivors:
        groups[key][1].append(mutant)
    for key, mutant in timed_out:
        groups[key][2].append(mutant)
    claimed, unadjudicated, stale = [], [], []
    for key, (named, lived, hung) in groups.items():
        n = min(len(named), len(lived))
        claimed += lived[:n]
        unadjudicated += [(key, m) for m in lived[n:]]
        k = min(len(named) - n, len(hung))
        claimed += hung[:k]
        stale += named[n + k:]
    return claimed, unadjudicated, stale


def off_scope(mutants, changed):
    """(ran, skipped): the mutants gremlins ran on a line outside `changed`,
    {file: lines}, and those it skipped on a line inside it (VTT-1379). A
    position that cannot be read fails whichever way it was treated."""
    ran, skipped = [], []
    for mutant in mutants:
        status, _, location = mutant
        parts = location.rsplit(":", 2)
        try:
            on = int(parts[1]) in changed.get(parts[0], ())
        except (IndexError, ValueError):
            on = None
        if status == "SKIPPED" and on is not False:
            skipped.append(mutant)
        elif status != "SKIPPED" and on is not True:
            ran.append(mutant)
    return ran, skipped


def _place(source, location):
    """`<file> on <the code of that line>` for a position gremlins names, the
    code read from `source`."""
    parts = location.rsplit(":", 2)
    try:
        lines, line = source[parts[0]], int(parts[1])
        if not 1 <= line <= len(lines):
            raise ValueError
    except (KeyError, IndexError, ValueError):
        return f"{parts[0]} on a line that cannot be read"
    return f"{parts[0]} on `{trimmed(lines[line - 1])[0].decode('utf-8', 'replace')}`"


def _by_position(item):
    """Sort key of a (key, (location, mutator)) pair: file, line, column."""
    file_, line, col = item[1][0].rsplit(":", 2)
    return (file_, int(line), int(col))


def _first_io_error(out):
    """The first apply/restore error WITH its cause, as one readable line.

    Cut at the next `ERROR:` because they glue: gremlins' Errorf writes no
    trailing newline, so a sibling error starts partway through the previous
    one's tab-indented cause.
    """
    m = MUTATION_IO_ERROR_RE.search(out)
    if not m:
        return ""
    tail = out[m.start():m.start() + 400]
    nxt = tail.find("ERROR:", 1)
    if nxt != -1:
        tail = tail[:nxt]
    return " ".join(tail.split())


def parse_survivors(output):
    """Return [(location, mutator)] from one gremlins run's output."""
    survivors = []
    for line in output.splitlines():
        m = LIVED_RE.match(line)
        if m:
            survivors.append((m.group(2), m.group(1)))
    return survivors


def parse_timed_out(output):
    """Return [(location, mutator)] for mutants gremlins abandoned.

    These are counted as detections per the ruling above, but they are NOT
    reliably so — see MAX_TIMEOUT_FRACTION's comment for the counterexample.
    They are the set this run did not actually measure, so they get printed.
    """
    out = []
    for line in output.splitlines():
        m = TIMED_OUT_RE.match(line)
        if m:
            out.append((m.group(2), m.group(1)))
    return out


def run_package(pkg, runner):
    """Run gremlins over pkg; return (survivors, timed_out, mutants), `mutants`
    being every mutant it printed as (status, mutator, location).

    Raises if the run did not complete, or if so many mutants timed out that
    the result says nothing about the ones that did not.
    """
    out = runner(pkg)

    # BEFORE anything is parsed. A run carrying these errors has no verdict to
    # extract, and reading one out of it is the defect: the numbers look exactly
    # like a good run's.
    broken = MUTATION_IO_ERROR_RE.findall(out)
    if broken:
        raise EquivalentsError(
            f"{pkg}: gremlins could not apply or restore {len(broken)} mutation(s), so this run "
            f"is NOT a measurement and no verdict may be read from it. A failed APPLY means the "
            f"test ran against CLEAN source; a failed RESTORE means every subsequent mutant in "
            f"the run was measured against already-corrupted source. The usual cause is a full "
            f"disk: gremlins copies the tree per mutant into $TMPDIR. Check free space and run "
            f"it again. First error:\n    {_first_io_error(out)}")

    # gremlins exits non-zero when mutants survive and no threshold is set, so
    # the exit code is not a failure signal here — the survivor list is.
    if "Mutation testing completed" not in out:
        raise EquivalentsError(
            f"gremlins produced no summary for {pkg} — it did not complete:\n{out}")

    tm = TIMEOUT_RE.search(out)
    km = KILLED_RE.search(out)
    if not tm or not km:
        # Failing open here would re-create the exact blind spot this gate was
        # built after: a grep that never looked at the `Timed out:` line
        # reported two packages as "100% efficacy" while a quarter to a
        # majority of their mutants went unevaluated.
        raise EquivalentsError(
            f"{pkg}: could not parse gremlins' summary counts (Killed/Lived/Timed out) — "
            f"the output format changed, so the timeout check cannot run and this result "
            f"cannot be trusted. gremlins is pinned at v0.6.0 for this reason; check the pin.")
    # The summary must account for every per-mutant line above it. Generic
    # where the check above is specific: it catches silent disappearance
    # whatever the cause, and it costs one regex.
    sm = SUMMARY_COUNTS_RE.search(out)
    if not sm:
        # FAIL CLOSED, like the counts check twelve lines above. Skipping the
        # tally on an unrecognised summary would put the gate back where it
        # started: quietly not looking.
        raise EquivalentsError(
            f"{pkg}: gremlins' summary lines did not parse, so the per-mutant tally cannot be "
            f"checked and this result cannot be trusted. The output format changed; gremlins is "
            f"pinned at v0.6.0 for exactly this reason, so check the pin.")
    claimed = sum(int(g) for g in sm.groups())
    mutants = MUTANT_LINE_RE.findall(out)
    printed = len(mutants)
    if printed == 0:
        # Every gated package has hundreds of mutants. Zero is not a clean
        # sweep, it is a run that measured nothing — a mis-scoped
        # --exclude-files, or a package that failed to parse.
        raise EquivalentsError(
            f"{pkg}: gremlins printed no per-mutant verdicts at all. That is a run which "
            f"measured nothing, not a package with nothing to measure — check --exclude-files "
            f"and that the package builds.")
    if claimed != printed:
        raise EquivalentsError(
                f"{pkg}: gremlins printed {printed} per-mutant line(s) but its summary accounts "
                f"for {claimed}. Mutant count is a pure function of the parsed source, so a "
                f"summary that does not add up is proof that mutants went missing — the result "
                f"cannot be trusted whatever the cause. A disk-exhausted run tallied 467 of 555 "
                f"this way and reported a clean efficacy.")

    timed_out = int(tm.group(1))
    evaluated = int(km.group(1)) + int(km.group(2))
    total = evaluated + timed_out
    if total > 0 and timed_out / total > MAX_TIMEOUT_FRACTION:
        raise EquivalentsError(
            f"{pkg}: {timed_out} of {total} mutants TIMED OUT ({timed_out / total:.0%}) — "
            f"a majority, so this is a broken measurement rather than detection, and "
            f"gremlins would still report a clean efficacy (it computes killed/(killed+"
            f"lived) and ignores timeouts). A test that BLOCKS on a long deadline is one "
            f"cause and the only one a test change fixes — dropping two mcp deadlines from "
            f"10s to 3s took that package from 58 timeouts to 1. A starved machine is the "
            f"other, and has nothing to do with the tests. Establish which before touching "
            f"one.")
    return parse_survivors(out), parse_timed_out(out), mutants


# gremlins derives each mutant's timeout from a BASELINE run of the package
# suite, times this. The baseline is timed in the run's own build cache, which
# prewarm has compiled the package's tests into (prewarm_args); it still moves
# with the machine's load.
#
# 30 rather than 10 buys headroom so a slow-but-correct mutant is not mistaken
# for a hung one. It costs wall clock and nothing else, which per Patrik's
# ruling (2026-07-28) is not a reason to prefer the flakier number.
TIMEOUT_COEFFICIENT = "30"


PACKAGE_CLAUSE_RE = re.compile(r"^package\s+(\w+)")


def declared_package(pkg_dir):
    """The package name declared by a directory's non-test .go files."""
    try:
        names = sorted(os.listdir(pkg_dir))
    except OSError:
        return None
    for name in names:
        if not name.endswith(".go") or name.endswith("_test.go"):
            continue
        with open(os.path.join(pkg_dir, name)) as fh:
            for line in fh:
                m = PACKAGE_CLAUSE_RE.match(line)
                if m:
                    return m.group(1)
    return None


def unresolvable_packages(packages, root="."):
    """Gated packages gremlins cannot resolve a test target for.

    gremlins picks a mutant's test target by walking UP from the mutated file
    for a directory whose NAME equals the declared package name. A `package
    main` in a directory not named `main` has no such ancestor, so gremlins
    falls back to the bare MODULE PATH and runs `go test github.com/owner/repo`
    — which does not resolve, exits 1, and exit 1 is precisely what gremlins
    scores as KILLED. Every mutant becomes a false kill in ~11ms, and the gate
    prints a clean measurement for a run that never executed a single test.

    This is the gate holding itself to its own standard. It exists because the
    failure is INVISIBLE from the outside: the output is indistinguishable from
    a genuinely well-tested package, and sampling a killable mutant to check
    cannot detect it — a constant "everything dies" verdict passes that check
    too. Only a provably EQUIVALENT mutant reported as killed gives it away.

    Found 2026-08-04 by review, in a change adding cmd/vtt to PACKAGES on the
    strength of "91 killed, 0 lived, ~9s" — while `go test ./cmd/vtt/` alone
    takes 29s. tools/toolgen had been in the gated set with the same defect,
    never measured. tools/mutation-scope.md carries both, with the manual
    measurements taken in their place.

    Returns [(pkg, declared_name, directory_name), ...]; empty is good.
    """
    bad = []
    for pkg in packages:
        rel = _norm_pkg(pkg)
        declared = declared_package(os.path.join(root, rel))
        if declared is None:
            # No Go source to read. run_package will fail on its own terms;
            # inventing a second diagnosis here would only obscure that one.
            continue
        dirname = os.path.basename(rel)
        if declared != dirname:
            bad.append((pkg, declared, dirname))
    return bad


# Symlinks that exist in the tree and are accounted for. The value is the
# REASON, and a reason must name which packages the symlink makes unmeasurable
# — that is the entire point of recording it. A bare "we know about this one"
# would let the next person gate a package this entry already forbids.
ALLOWED_SYMLINKS = {
    # Empty, and that is the healthy state. The repo carried exactly one
    # tracked symlink — scenarios/testdata/dnd45e-minimal-adventures/
    # goblin-ambush — which existed only because `serve --adventures-dir
    # ./adventures` could not boot a mixed-ruleset library. loadAdventuresDir
    # now selects by ruleset, so the fixture is gone and cmd/vtt's tests no
    # longer depend on a path gremlins drops.
    #
    # An entry here must name which packages the symlink makes unmeasurable;
    # that is the whole point of recording one rather than merely tolerating
    # it. Prefer removing the symlink to adding an entry.
}

# Not part of the Go module, and node_modules is full of symlinks: walking it
# would make this guard both slow and permanently red.
UNWALKED_DIRS = {".git", "node_modules"}


def dropped_symlinks(root=".", allowed=None):
    """Symlinks in the tree that are not recorded in ALLOWED_SYMLINKS.

    gremlins copies the module before mutating it, and that copy DROPS
    symlinks: `copyPath` (workdir.go:142) switches on `mode.IsDir()` and
    `mode.IsRegular()`, a symlink is neither, so it falls through the switch
    and is skipped with no error. The path is simply absent from the copy.

    A test that reads it then fails in the copy for EVERY mutant, exiting 1 —
    and exit 1 is precisely what gremlins scores as KILLED
    (getTestFailedStatus, executor.go:257). So the package reports perfect
    efficacy having detected nothing. Same constant verdict as
    unresolvable_packages() above, reached by a different route, and just as
    invisible from the output.

    Only exit 1 does this. Exit 2 is NOT VIABLE and every OTHER non-zero exit
    is scored LIVED, so the neighbouring failure inverts: a suite killed by a
    signal yields false SURVIVORS rather than false kills. The distinction is
    worth keeping straight — the two mistakes have opposite symptoms.

    Found 2026-08-05: cmd/vtt's published "75 killed, no genuine survivors
    among the 77 evaluated" was this, not a well-tested package. Its scenario
    tests boot against scenarios/testdata/dnd45e-minimal-adventures, whose only
    entry is a symlink, and in the copy that directory is empty.

    Returns repo-relative paths, sorted; empty is good.
    """
    if allowed is None:
        allowed = ALLOWED_SYMLINKS
    for path, reason in sorted(allowed.items()):
        if not reason or not reason.strip():
            raise EquivalentsError(
                f"ALLOWED_SYMLINKS[{path!r}] has no reason. An excuse with no argument is how "
                f"a real gap becomes a permanent one in writing — the reason must name which "
                f"packages this symlink makes unmeasurable.")

    found = []
    for dirpath, dirnames, filenames in os.walk(root):
        # Check BEFORE pruning. A symlink NAMED `node_modules` is a dropped
        # symlink like any other, and skipping it for its name would give the
        # guard a hole shaped exactly like its own exclusion list.
        for name in list(dirnames) + filenames:
            full = os.path.join(dirpath, name)
            if not os.path.islink(full):
                continue
            rel = os.path.relpath(full, root).replace(os.sep, "/")
            if rel not in allowed:
                found.append(rel)
        dirnames[:] = [d for d in dirnames if d not in UNWALKED_DIRS]
    return sorted(found)


# Spell it so, never `main`: a local `main` ahead of it moves the merge base past
# commits nobody mutated.
BASE_REF = "origin/main"


def _git(root, *args):
    """git's output in `root`, or None when it fails."""
    try:
        proc = subprocess.run(["git", "-C", root, *args], capture_output=True, text=True)
    except OSError:
        return None
    return proc.stdout if proc.returncode == 0 else None


def _mutable(path):
    """Whether gremlins mutates a file of this name."""
    return path.endswith(".go") and not path.endswith("_test.go")


def owning_package(path, packages=PACKAGES):
    """The gated package whose run mutates the file at `path`, named from the
    repository: the deepest gated directory above it, or None."""
    above = [name for name in map(_norm_pkg, packages) if path.startswith(name + "/")]
    return max(above, key=len, default=None)


def changed_lines(base=BASE_REF, packages=PACKAGES, root="."):
    """(the merge base's commit, {package: {file named from the package: lines}})
    for the lines of gated, non-test Go that differ from the merge base with
    `base`. `root` is the top of the work tree.

    Raises EquivalentsError when the answer is not known: DO NOT turn one of
    them into an empty scope, which reads as "nothing changed" (VTT-1380,
    VTT-1381).
    """
    if _git(root, "rev-parse", "--verify", "--quiet", base + "^{commit}") is None:
        raise EquivalentsError(
            f"{base} does not resolve to a commit here, so there is no saying which lines "
            f"this branch changed, and nothing is mutated on a guess. Run `git fetch origin "
            f"main` and run it again.")
    commit = (_git(root, "merge-base", base, "HEAD") or "").strip()
    if not commit:
        raise EquivalentsError(
            f"{base} and HEAD have no merge base git can name, so there is no saying which "
            f"lines this branch changed.")
    untracked = _git(root, "ls-files", "-z", "--others", "--exclude-standard")
    if untracked is None:
        raise EquivalentsError("git could not list the untracked files of this tree.")
    stray = sorted(path for path in untracked.split("\0")
                   if _mutable(path) and owning_package(path, packages))
    if stray:
        raise EquivalentsError(
            f"{', '.join(stray)} {'is' if len(stray) == 1 else 'are'} in a gated package and "
            f"git does not track {'it' if len(stray) == 1 else 'them'}, so gremlins' diff "
            f"cannot hold {'its' if len(stray) == 1 else 'their'} lines and would skip every "
            f"mutant on them. Run `git add -N` on each, or commit, and run it again.")
    # added_lines reads the process's directory.
    here = os.getcwd()
    os.chdir(root)
    try:
        # No rename detected, here and in SCOPED_GIT_SETTINGS: gremlins reads from
        # inside the package, where a move's other half is out of view.
        added = prose.added_lines(base, renames=False)
    except (OSError, subprocess.SubprocessError) as exc:
        raise EquivalentsError(f"the diff against {base} could not be read: {exc}") from None
    finally:
        os.chdir(here)
    if added is None:
        raise EquivalentsError(
            f"the diff against {base} names a file whose lines could not be told apart (the "
            f"line above says which), so the changed lines are not known.")
    scope = {}
    for path, lines in added.items():
        name = owning_package(path, packages) if _mutable(path) else None
        if name is not None:
            scope.setdefault(name, {})[path[len(name) + 1:]] = set(lines)
    return commit, scope


def gremlins_args(pkg, packages=PACKAGES, base=None):
    """The arguments gremlins is given for one package, excluding its GATED
    children. With `base` it is named no path and told to run only the lines
    that differ from that ref (VTT-1377): START IT IN THE PACKAGE'S DIRECTORY.

    `unleash ./internal/rules/` RECURSES into subdirectories and reports those
    mutants relative to the package it was given — `conformance/conformance.go`
    rather than `internal/rules/conformance/conformance.go`. With both the
    parent and the child in PACKAGES that is wrong twice: the same mutant is
    measured under two different keys, so an adjudication written for the child
    does not match the parent's report and an already-excused survivor is
    called unadjudicated; and it costs the runtime twice (internal/adventure's
    run carried 23 of its child's mutants, internal/rules' carried 60).

    Only GATED children are excluded. A subdirectory that is not separately in
    PACKAGES is measured here or nowhere, and dropping it would trade a visible
    gap for an invisible one — the failure this whole gate exists to prevent.

    Exclusion goes through gremlins' own --exclude-files rather than filtering
    its output, per this file's header: 8 of 9 defects across five review
    rounds of the coverage gate lived in hand-rolled enforcement code, and the
    fix was always to hand the job back to the toolchain.

    THE REGEXP IS ANCHORED TO THE PACKAGE-RELATIVE PATH, which is what makes a
    bare `^conformance/` correct and is the one thing here no unit test can
    own -- it is a property of the pinned gremlins, not of this code. In
    v0.6.0: engine.go:73 roots an os.DirFS at the directory unleash was given,
    engine.go:104 walks it from ".", and exclusion/rules.go:43 does a plain
    regexp MatchString against that relative path with no (?m), so `^` is
    start-of-text. Consequently `conformance_helpers.go` cannot match (needs a
    literal `/`) and `foo/conformance/bar.go` cannot either (not at position
    0). RE-VERIFY THOSE THREE LINES ON A VERSION BUMP; the tests below assert
    the argv, not gremlins' honouring of it.
    """
    args = ["unleash"] + ([pkg] if base is None else ["--diff", base])
    args += ["--workers", "1", "--timeout-coefficient", TIMEOUT_COEFFICIENT,
            # WHICH VERDICTS GET PRINTED, pinned explicitly — l,c,t,k,v,s being
            # lived, not-covered, timed-out, killed, not-viable, skipped
            # (report/logger.go:58-74). 'r' (runnable) is omitted: it only
            # occurs under --dry-run.
            #
            # This closes a hole that had nothing to do with disks. The flag
            # defaults to EMPTY and gremlins binds it through viper, so
            # GREMLINS_UNLEASH_OUTPUT_STATUSES in the environment — or a
            # .gremlins.yaml anywhere up the tree — beats an unset flag. With
            # `=k` exported, MEASURED 2026-08-10 on internal/adventure, the
            # LIVED line vanishes while the summary still says `Lived: 1`. This
            # gate reads survivors from the LINES, so it would have reported
            # zero survivors and PASSED over a real one. An environment
            # variable could silence the gate.
            "--output-statuses", "lctkvs"]
    parent = _norm_pkg(pkg)
    for other in packages:
        child = _norm_pkg(other)
        # Trailing slash on the prefix so internal/rulesets is not read as a
        # child of internal/rules.
        if child != parent and child.startswith(parent + "/"):
            rel = child[len(parent) + 1:]
            args += ["--exclude-files", f"^{re.escape(rel)}/"]
    return args


# What git is told while gremlins reads its own `git diff` in a scoped run. Keep
# every one: without `diff.relative` no file name matches and every mutant is
# skipped, with context lines gremlins reads a changed region short, and with
# renames detected a moved file is read differently here and in changed_lines
# (test_git_is_told_to_answer_from_the_package_with_no_context,
# test_git_is_told_to_detect_no_rename).
SCOPED_GIT_SETTINGS = (("diff.relative", "true"), ("diff.context", "0"),
                       ("diff.noprefix", "false"), ("diff.mnemonicPrefix", "false"),
                       ("diff.renames", "false"))


def scoped_git_env(env):
    """A copy of `env` carrying SCOPED_GIT_SETTINGS after any setting it already
    holds, and no external diff program."""
    env = dict(env)
    env.pop("GIT_EXTERNAL_DIFF", None)
    try:
        held = int(env.get("GIT_CONFIG_COUNT") or 0)
    except ValueError:
        raise EquivalentsError(
            f"GIT_CONFIG_COUNT is {env['GIT_CONFIG_COUNT']!r} in the environment, which git "
            f"cannot read, so gremlins' diff would not be the one this step computed.") from None
    for i, (key, value) in enumerate(SCOPED_GIT_SETTINGS, held):
        env[f"GIT_CONFIG_KEY_{i}"] = key
        env[f"GIT_CONFIG_VALUE_{i}"] = value
    env["GIT_CONFIG_COUNT"] = str(held + len(SCOPED_GIT_SETTINGS))
    return env


def invocation(pkg, cache, binary, base=None, env=None, root=".", packages=PACKAGES):
    """(argv, directory, environment) of one gremlins run under the build cache
    `cache`: over the package whole, or with `base` over the lines that differ
    from it (VTT-1377)."""
    env = dict(os.environ if env is None else env, GOCACHE=cache)
    if base is None:
        return [binary] + gremlins_args(pkg, packages), root, env
    return ([binary] + gremlins_args(pkg, packages, base),
            os.path.join(root, _norm_pkg(pkg)), scoped_git_env(env))


def _execute_apart(argv, directory, env):
    """(exit code, stdout, stderr) of one program run to its end."""
    proc = subprocess.run(argv, cwd=directory, env=env, capture_output=True, text=True)
    return proc.returncode, proc.stdout, proc.stderr


def _execute(argv, directory, env):
    """(exit code, everything printed) of one program run to its end."""
    code, out, err = _execute_apart(argv, directory, env)
    return code, out + err


@functools.lru_cache(maxsize=None)
def gremlins_binary(root=".", execute=_execute_apart):
    """The built gremlins. Resolve it HERE, under the machine's cache, never by
    `go tool gremlins` under a private one, which builds it again each run.
    Read the path from stdout alone: `go` reports a download on stderr."""
    try:
        code, out, err = execute(["go", "tool", "-n", "gremlins"], root, None)
    except OSError as exc:
        code, out, err = 1, "", str(exc)
    path = out.strip()
    if code != 0 or not os.path.isfile(path):
        raise EquivalentsError(
            f"`go tool -n gremlins` did not name the built gremlins:\n{out}{err}")
    return path


def private_cache_dir(root="."):
    """The build cache of the gremlins runs made from the work tree at `root`:
    one name per work tree, so a leftover is found at the next start."""
    tree = hashlib.sha256(os.path.realpath(root).encode("utf-8")).hexdigest()[:16]
    return os.path.join(tempfile.gettempdir(), "vtt-mutation-gocache-" + tree)


def prewarm_args(pkg):
    """The command that compiles what gremlins' own baseline run compiles, and
    runs no test. Keep it the pattern gremlins times: a cache missing any of it
    stretches the baseline and with it every mutant's deadline."""
    return ["go", "test", "-cover", "-run", "^$", "./" + _norm_pkg(pkg) + "/..."]


def prewarm(pkg, cache, root=".", execute=_execute):
    code, out = execute(prewarm_args(pkg), root, dict(os.environ, GOCACHE=cache))
    if code != 0:
        raise EquivalentsError(
            f"{pkg}: its tests did not compile into the run's own build cache, so gremlins' "
            f"baseline would time a compile and no deadline would mean what it says:\n{out}")


def run_in_private_cache(pkg, start, warm, directory):
    """What `start(pkg, directory)` answers, `directory` being a build cache
    made for this one run, filled by `warm(pkg, directory)` and removed after
    it. Keep the removal in the `finally`: a cache left behind is what filled
    the volume."""
    shutil.rmtree(directory, ignore_errors=True)
    os.makedirs(directory)
    try:
        warm(pkg, directory)
        return start(pkg, directory)
    finally:
        shutil.rmtree(directory, ignore_errors=True)


def start_gremlins(pkg, base=None, root=".", execute=_execute, warm=prewarm,
                   binary=gremlins_binary):
    """gremlins' output for one package, run whole, or with `base` over the
    lines that differ from it."""
    def start(pkg, cache):
        return execute(*invocation(pkg, cache, binary(root), base=base, root=root))[1]

    return run_in_private_cache(pkg, start, lambda pkg, cache: warm(pkg, cache, root),
                                private_cache_dir(root))


def default_runner(pkg):
    return start_gremlins(pkg)


def scoped_runner(pkg):
    return start_gremlins(pkg, base=BASE_REF)


def _disk_targets():
    """The directories whose volumes hold the floor. A run writes only under the
    first, tree copies and private_cache_dir alike. KEEP GOCACHE: dropping it
    narrows the floor, which is its own decision (CLAUDE.md rule 2)."""
    targets = [tempfile.gettempdir()]
    cache = go_cache()
    if cache:
        targets.append(cache)
    return targets


def _free(path):
    try:
        return shutil.disk_usage(path).free
    except OSError:
        # An unreadable path must not silently lower the floor to nothing.
        return float("inf")


def lock_path(root="."):
    """The file a mutation run in the work tree at `root` holds locked. Keep it
    BESIDE private_cache_dir, never inside: that directory is removed."""
    return private_cache_dir(root) + ".lock"


@contextlib.contextmanager
def run_lock(path):
    """Whether this process now holds the lock file at `path`, alone; it is let
    go and the file removed on the way out. Remove the file BEFORE closing it,
    and keep the check that the file locked is still the one at `path`: a lock
    taken on a file already removed excludes nobody."""
    held = None
    while held is None:
        handle = open(path, "a")
        try:
            fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except OSError:
            handle.close()
            break
        try:
            current = os.fstat(handle.fileno()).st_ino == os.stat(path).st_ino
        except OSError:
            current = False
        if current:
            held = handle
        else:
            handle.close()
    try:
        yield held is not None
    finally:
        if held is not None:
            with contextlib.suppress(FileNotFoundError):
                os.remove(path)
            held.close()


def chosen_packages(packages, scope):
    """The packages a run starts gremlins in: all of them, or with a `scope`
    those holding a changed line."""
    if scope is None:
        return list(packages)
    # Keep the test for a line: gremlins reads a diff with no file in it as
    # every line changed (test_an_empty_diff_mutates_nothing).
    return [p for p in packages if any(scope[1].get(_norm_pkg(p), {}).values())]


def run(equivalents_path, packages=PACKAGES, runner=default_runner,
        out=sys.stdout, err=sys.stderr, root=".", free_bytes=None,
        cache_bytes=None, scope=None, stamp_path=None, state_of=None):
    """Judge one mutation run and answer its exit code. With no `scope` it is
    the whole run, over every package given. With one, as changed_lines
    answers it, it is the run over a branch's changed lines: only packages
    holding a changed line are run, and the run is held to those lines.

    At `stamp_path` the whole run writes what it measured once it has measured
    every package, and the run over changed lines reads it.

    A run that starts gremlins holds lock_path from before its first package to
    its end. Take the lock BEFORE anything is removed: a second run would
    delete the build cache the first compiles into, and gremlins scores the
    `go test` that then fails as a kill
    (test_a_second_run_in_the_work_tree_is_refused_and_removes_nothing)."""
    def judge():
        return _run(equivalents_path, packages, runner, out, err, root, free_bytes,
                    cache_bytes, scope, stamp_path, state_of)

    if not chosen_packages(packages, scope):
        return judge()
    with run_lock(lock_path(root)) as held:
        if not held:
            print("check:mutation: a mutation run is already in progress in this work tree, "
                  "so this one was not started.", file=err)
            return 1
        return judge()


def _room(free_bytes, cache_bytes, scope, err):
    """Whether the disk lets a run start, printing the refusal or the
    warning."""
    # BEFORE anything is spent. Discovering a full disk as a corrupt verdict is
    # the failure this whole file's error handling is about; discovering it as
    # a number, up front, costs nothing.
    #
    # $TMPDIR rather than the repo: that is where gremlins copies the tree per
    # mutant, and on this platform it is a different volume from the source in
    # principle even though it is not in practice.
    if free_bytes is None:
        # BOTH volumes, whichever is tighter. $TMPDIR takes the per-mutant tree
        # copies and the run's own build cache (private_cache_dir). KEEP reading
        # GOCACHE's volume, which a run does not write to: narrowing the floor
        # is its own decision (CLAUDE.md rule 2).
        free_bytes = min(_free(d) for d in _disk_targets())
    floor = WHOLE_RUN_MIN_FREE_BYTES if scope is None else MIN_FREE_BYTES
    if free_bytes < floor:
        print(f"check:mutation: {free_bytes / 1024**3:.1f} GiB free on "
              f"{tempfile.gettempdir()}, and this needs at least "
              f"{floor / 1024**3:.0f} GiB. gremlins copies the tree per mutant, and "
              f"the build cache of the package being run stands beside the copies. Free some "
              f"space (`go clean -cache` empties the machine's build cache) and try again. "
              f"REFUSING RATHER THAN RUNNING: out of space, gremlins fails to apply or restore "
              f"mutations, scores the result anyway, prints a normal summary and exits as "
              f"a pass — a wrong answer that looks exactly like a right one.",
              file=err)
        return False

    # PAST the floor, so this run is going ahead. The floor is a cliff; this is
    # the ramp, while there is still room to act.
    if free_bytes < CACHE_WARN_FREE_BYTES:
        if cache_bytes is None:
            cache_bytes = cache_size(go_cache())
        recover = ("" if cache_bytes is None else
                   f" `go clean -cache` would recover about "
                   f"{cache_bytes / 1024**3:.1f} GiB of that.")
        print(f"check:mutation: {free_bytes / 1024**3:.1f} GiB free, heading for the "
              f"{floor / 1024**3:.0f} GiB floor that refuses to run at all. "
              f"Running anyway — this is a warning, not a floor. Once the volume actually "
              f"fills, Bash stops working, so the failure does not even present as a "
              f"gate failure.{recover}",
              file=err)
    return True


def _run(equivalents_path, packages, runner, out, err, root, free_bytes,
         cache_bytes, scope, stamp_path, state_of):
    commit, changed = scope or (None, {})
    began = None
    if scope is None and stamp_path:
        began = (state_of or tree_state)(root)
        if began is None:
            print("check:mutation: git cannot say which commit is checked out here, so a "
                  "whole run could not say afterwards what it measured. Nothing was run.",
                  file=err)
            return 1
    chosen = chosen_packages(packages, scope)
    if scope is not None and not chosen:
        # BEFORE the entries: it holds whatever the step then finds (VTT-1378).
        print(f"check:mutation: no line of gated, non-test Go was added or changed since "
              f"{commit[:12]}, the merge base with {BASE_REF}, so nothing was mutated.",
              file=out)

    # ONLY where a run starts: a step that mutates nothing spends no disk
    # (VTT-1387).
    if chosen and not _room(free_bytes, cache_bytes, scope, err):
        return 1

    # BEFORE anything is measured: a package gremlins cannot resolve reports
    # every mutant as killed, so letting the loop below run would print `ok`
    # lines that establish nothing.
    unresolvable = unresolvable_packages(packages, root=root)
    if unresolvable:
        for pkg, declared, dirname in unresolvable:
            print(f"check:mutation: {pkg} declares `package {declared}` in a directory named "
                  f"`{dirname}`. gremlins resolves a test target by matching the directory name "
                  f"to the package name, so it falls back to the bare module path, `go test` "
                  f"exits 1 for an unresolvable package, and EVERY mutant is scored KILLED in "
                  f"milliseconds. The measurement would be worthless. Remove it from PACKAGES "
                  f"and record it in tools/mutation-scope.md.", file=err)
        return 1

    # Also before anything is measured: a symlink gremlins drops silently makes
    # every test that reads it fail in the copy, under every mutant.
    try:
        stray = dropped_symlinks(root=root)
    except EquivalentsError as exc:
        print(f"check:mutation: {exc}", file=err)
        return 1
    if stray:
        for path in stray:
            print(f"check:mutation: {path} is a symlink. gremlins' workdir copy switches on "
                  f"IsDir()/IsRegular() and drops symlinks with no error, so any test that reads "
                  f"this path fails in the copy under EVERY mutant — and exit 1 is what gremlins "
                  f"scores as KILLED. Replace it with a real file or directory. If it must stay "
                  f"AND it is committed, record it in ALLOWED_SYMLINKS with the packages it makes "
                  f"unmeasurable — never record an untracked local one, which would red the gate "
                  f"for every other clone.", file=err)
        return 1

    try:
        entries = read_equivalents(equivalents_path)
    except (EquivalentsError, OSError) as exc:
        print(f"check:mutation: {exc}", file=err)
        return 1

    # BEFORE the run, because it costs milliseconds and the reader should have
    # it in front of them while the run goes on. NOT a `return`: the
    # run still measures the code correctly, and the same invocation goes on to
    # print each unadjudicated survivor's code ready to compare with the entry.
    faults = entry_faults(entries, root=root)
    for e, fault in faults:
        print(f"check:mutation: {equivalents_path} lists {describe(e)}, but {fault}. AN "
              f"ADJUDICATION THE TREE REFUTES EXCUSES NOTHING, which is worse than an "
              f"unadjudicated survivor. Read the source, find the code this entry's reason "
              f"describes, and correct the entry — do not delete it.", file=err)

    unadjudicated = []
    unreadable = []
    stale = []
    seen = set()
    unevaluated = 0
    for pkg in chosen:
        name = _norm_pkg(pkg)
        source = package_source(root, pkg)
        try:
            survivors, timed_out, mutants = run_package(pkg, runner)
        except EquivalentsError as exc:
            print(f"check:mutation: {exc}", file=err)
            return 1
        if scope is None:
            skipped = [m for m in mutants if m[0] == "SKIPPED"]
            if skipped:
                print(f"check:mutation: {name}: gremlins skipped {len(skipped)} mutant(s) in a "
                      f"whole run, the first {skipped[0][2]} {skipped[0][1]}, so this run did "
                      f"not measure the package (VTT-1383). Nothing here asks gremlins to skip: "
                      f"look for GREMLINS_UNLEASH_DIFF in the environment, or a "
                      f"`.gremlins.yaml` in this directory or above it.", file=err)
                return 1
        else:
            ran, skipped = off_scope(mutants, changed[name])
            for status, mutator, location in ran[:1]:
                print(f"check:mutation: {name}: gremlins ran {len(ran)} mutant(s) on a line this "
                      f"step did not compute as changed since {commit[:12]}, the first in "
                      f"{_place(source, location)} ({location} {mutator}, {status}). That is not "
                      f"the run this step scoped, so no verdict is read from it (VTT-1379). "
                      f"Two causes are known, and they need not be the only ones: the tree "
                      f"was edited between this step's reading of it and gremlins', or "
                      f"gremlins' own `git diff` came back empty or unparsed, which it reads "
                      f"as every line changed (look for a `diff.external` in git's "
                      f"configuration).", file=err)
            for status, mutator, location in skipped[:1]:
                print(f"check:mutation: {name}: gremlins skipped {len(skipped)} mutant(s) on a "
                      f"line this branch changed, the first in {_place(source, location)} "
                      f"({location} {mutator}). A scope that matched nothing is not a clean run "
                      f"(VTT-1379). gremlins matches its diff to files named from the directory "
                      f"it was started in: check SCOPED_GIT_SETTINGS and that directory, and "
                      f"that the tree was not edited while this ran. Those are the causes "
                      f"known, and need not be the only ones.", file=err)
            if ran or skipped:
                return 1
        survivors = [tuple(s) for s in survivors]
        timed_out = [tuple(t) for t in timed_out]
        lived, cannot = [], []
        for location, mutator in survivors:
            key = resolve(source, name, location, mutator)
            if key is None:
                cannot.append((name, location, mutator))
            else:
                lived.append((key, (location, mutator)))
        # A timed-out mutant whose line cannot be read is no survivor, so it
        # fails nothing; it just cannot hold an entry.
        hung = [(key, t) for t in timed_out
                if (key := resolve(source, name, t[0], t[1])) is not None]
        mine = [e for e in entries if e.package == name]
        seen.add(name)
        claimed, unclaimed, gone = claims(mine, sorted(lived, key=_by_position),
                                          sorted(hung, key=_by_position))
        stale += gone
        unreadable += cannot
        for key, mutant in unclaimed:
            sharing = sorted(m[0] for k, m in lived if k == key)
            named = sum(1 for e in mine if entry_key(e) == key)
            unadjudicated.append((name, mutant, key, sharing, named,
                                  copies_in(source, key[1], key[5])))
        # A TIMED OUT MUTANT CAN HOLD AN ENTRY. A timeout is a detection for
        # the verdict (Patrik, 2026-07-28) but NOT an evaluation, so it is no
        # evidence that an adjudication expired: an entry on its code is not
        # stale. Nothing is excused that would otherwise fail, since a timed-out
        # mutant never joins `unadjudicated` either.
        claimed_timeouts = [t for t in timed_out if t in claimed]

        adjudicated = len(survivors) - len(unclaimed) - len(cannot)
        note = f", {len(timed_out)} TIMED OUT (counted as killed, NOT measured)" if timed_out else ""
        if claimed_timeouts:
            note += (f"; {len(claimed_timeouts)} of those hold an adjudication this run "
                     f"did not re-test, so the entry count will exceed the adjudicated count")
        print(f"ok  {name}: {len(survivors)} survivor(s), {adjudicated} adjudicated{note}", file=out)
        # Name them. A timed-out mutant can be a genuine survivor (see
        # MAX_TIMEOUT_FRACTION), so the one thing the gate must not do is let
        # them vanish between gremlins' output and this report.
        for location, mutator in timed_out:
            print(f"    timed out: {name} {location} {mutator} — NOT EVALUATED, "
                  f"counted as killed", file=out)
        unevaluated += len(timed_out)

    # ONCE, not once per mutant, and naming both causes this repo has
    # actually measured. The advice used to ride every timeout line and name
    # only the first — which on 2026-08-29 sent a session hunting a hang that
    # did not exist. See check_mutation_test.py's TimeoutAdviceTest.
    if unevaluated:
        print(f"\ncheck:mutation: {unevaluated} mutant(s) above were NOT EVALUATED and are "
              f"counted as killed. TWO different failures wear that label here and the fix "
              f"for one is wrong for the other. (1) A TEST THAT BLOCKS under the mutant, "
              f"hanging the suite instead of failing it — make it fail fast. "
              f"(2) A RUN STARVED of the machine, where nothing blocks and no deadline moved: "
              f"on 2026-08-29 all 179 mutants in one client file timed out inside a full `task "
              f"check` while a standalone run of that same file killed 172 of them. DO NOT "
              f"CHANGE A TEST on one run's count. Every mutant's deadline is gremlins' own "
              f"baseline time times TIMEOUT_COEFFICIENT, so two runs are comparable only at "
              f"the same machine load — tools/mutation-scope.md: compare like with like.",
              file=out)

    failed = bool(faults) or bool(unreadable)
    stale += [e for e in entries if e.package not in seen]
    # Only a run that measured every mutant of its packages can call an entry
    # stale (VTT-1376).
    if scope is not None:
        stale = []
    # An entry the tree refutes is stale as well, and gets the one message
    # above: "remove the entry" beside "do not delete it" would lose the reason.
    faulted = {id(e) for e, _ in faults}
    stale = [e for e in stale if id(e) not in faulted]

    for name, location, mutator in unreadable:
        print(f"check:mutation: {name} {location} {mutator} SURVIVED, and its line cannot be read "
              f"from the source the run measured, or its column falls outside the code on it, so "
              f"the gate cannot tell which code it sits on. It claims nothing and fails (VTT-304).",
              file=err)
        failed = True

    for name, (location, mutator), key, sharing, named, copies in unadjudicated:
        note = ""
        if len(sharing) > 1:
            note = (f" ({len(sharing)} survive on that code, at {', '.join(sharing)}, and "
                    f"{named} {'entry names' if named == 1 else 'entries name'} it)")
        print(f"check:mutation: {name} {location} {mutator} SURVIVED and is not adjudicated{note} — "
              f"write a test that kills it, or (only if no observable can distinguish it) add it "
              f"to {equivalents_path} with the reason:\n"
              f"{name}  {key[1]}  {mutator}  offset={key[3]}  nth={key[4]}  copies={copies}\n"
              f"    code: {key[5]}\n"
              f"    {PLACEHOLDER}", file=err)
        failed = True

    # A stale entry is one no surviving or timed-out mutant has the key of
    # (VTT-1376). DO NOT have this line say why, or pick a remedy from the
    # survivors printed above it: the gate does not look up what became of
    # the mutant under the key, and a survivor beside the entry may be
    # nobody's, so the line names where the reader looks (VTT-308).
    for e in stale:
        print(f"check:mutation: {equivalents_path} lists {describe(e)}, which no longer survives "
              f"under that key (the fields and code just named): this run reports no surviving "
              f"or timed-out mutant under it, and that alone does not say the mutant was "
              f"killed. This run found this entry's code in that file on as many lines as the "
              f"entry records, so a survivor printed on other code is on another line than "
              f"that code, unless the file changed between that count and the measuring of its "
              f"mutants. Look above, in this same run's output, for a survivor in that file. "
              f"If one is printed unadjudicated, with an entry ready to paste under it, "
              f"compare its header and code line with this entry's: it may be this entry's "
              f"mutant under another key. Read this entry's reason against that mutant where "
              f"it stands in the file, not against the code line printed there alone. If the "
              f"reason describes that mutant and holds there, re-key this entry instead of "
              f"deleting it: give it the header and code line printed there. If it describes "
              f"that mutant and no longer holds, this entry is wrong: remove it. If it does "
              f"not describe that mutant, the survivor is another mutant. In both of those "
              f"cases that survivor needs a test or an entry of its own. If one is printed as "
              f"a survivor the gate cannot read (VTT-304), it may be this entry's mutant too: "
              f"leave this entry as it is until a run can read that survivor. When no survivor "
              f"above is this entry's mutant, make the mutation by hand and run the tests, "
              f"since this run's output does not show a kill: if a test now kills the mutant, "
              f"remove the entry so it cannot pre-approve a future survivor; if none does, "
              f"leave the entry and find out why this run did not report its mutant.",
              file=err)
        failed = True

    # HERE and no earlier: every return above this line is a run that was refused
    # or that did not measure every package (VTT-1385).
    if began is not None:
        try:
            write_stamp(stamp_path, began[0], began[1], not failed)
        except OSError as exc:
            print(f"check:mutation: the whole run's stamp could not be written to "
                  f"{stamp_path}: {exc}", file=err)
    if not failed and scope is None:
        print(f"\ncheck:mutation: {len(packages)} packages, zero unadjudicated survivors.",
              file=out)
    elif not failed and chosen:
        print(f"\ncheck:mutation: {len(chosen)} package(s) hold lines changed since "
              f"{commit[:12]}, the merge base with {BASE_REF}: zero unadjudicated survivors "
              f"on those lines.", file=out)
    # The verdict is already made: this line never changes it (VTT-1384).
    if scope is not None and stamp_path:
        print(last_whole_run(stamp_path), file=out)
    return 1 if failed else 0


# Local to the work tree, under the ignored reports/: a committed stamp would
# say in git what one work tree measured.
STAMP_PATH = os.path.join("reports", "mutation-whole-run.json")


def tree_state(root="."):
    """(the commit checked out, whether nothing differs from it), or None when
    git cannot say. An untracked file under a __pycache__ directory is no
    difference: the self-tests the whole run's task starts with can leave them
    (test_the_bytecode_python_leaves_behind_is_no_uncommitted_change)."""
    commit = (_git(root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}") or "").strip()
    status = _git(root, "status", "--porcelain", "--untracked-files=all")
    if not commit or status is None:
        return None
    differs = [line for line in status.splitlines() if line.strip()
               and not (line.startswith("?? ")
                        and "__pycache__" in line[3:].strip('"').split("/")[:-1])]
    return commit, not differs


def write_stamp(path, commit, clean, passed):
    """Write the whole run's stamp whole: through a temporary file and a rename."""
    os.makedirs(os.path.dirname(path) or ".", exist_ok=True)
    tmp = path + ".tmp"
    try:
        with open(tmp, "w", encoding="utf-8") as fh:
            json.dump({"commit": commit, "clean": clean, "passed": passed}, fh)
        os.replace(tmp, path)
    except BaseException:
        if os.path.exists(tmp):
            os.unlink(tmp)
        raise


def last_whole_run(path):
    """The line the run over changed lines prints from the stamp at `path`
    (VTT-1384). A stamp lacking a field cannot be read; one whose `clean` or
    `passed` is anything but true is read as saying it was not."""
    if not os.path.exists(path):
        return ("check:mutation: no whole run has been made in this work tree. `task "
                "check:mutation:full` makes one, when the owner asks for it.")
    try:
        with open(path, encoding="utf-8") as fh:
            stamp = json.load(fh)
        commit, clean, passed = stamp["commit"], stamp["clean"], stamp["passed"]
        if not isinstance(commit, str) or not commit:
            raise ValueError
    except (OSError, ValueError, KeyError, TypeError, AttributeError):
        return f"check:mutation: the stamp of the last whole run, {path}, cannot be read."
    return (f"check:mutation: the last whole run in this work tree measured {commit[:12]}"
            + ("" if clean is True else " on a tree with uncommitted changes")
            + ("" if passed is True else " and failed") + ".")


def main(argv):
    if len(argv) != 3 or argv[1] not in ("changed", "whole"):
        print("usage: check-mutation.py changed <equivalents-file>   the lines this branch "
              "changed\n       check-mutation.py whole <equivalents-file>     every gated "
              "package, whole", file=sys.stderr)
        return 2
    if argv[1] == "whole":
        return run(argv[2], stamp_path=STAMP_PATH)
    try:
        scope = changed_lines()
    except EquivalentsError as exc:
        print(f"check:mutation: {exc}", file=sys.stderr)
        return 1
    return run(argv[2], runner=scoped_runner, scope=scope, stamp_path=STAMP_PATH)


if __name__ == "__main__":
    sys.exit(main(sys.argv))
