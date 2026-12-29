"""Independent QA tests for the Go mutation gate (tools/check-mutation.py).

Derived from docs/superpowers/specs/2026-10-10-a-mutation-adjudication-is-keyed-by-its-code-design.md,
the requirement rows VTT-298..VTT-304, and the decisions D1-D20 of
docs/superpowers/plans/2026-10-10-a-mutation-adjudication-is-keyed-by-its-code.md.
The gate is loaded by import only; gremlins is replaced by a fake runner that
reports positions in the tree as it stands when the runner is called.
"""

import contextlib
import importlib.util
import io
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest

sys.dont_write_bytecode = True

GATE = os.environ.get(
    "CHECK_MUTATION_PATH",
    os.path.join(os.path.dirname(os.path.abspath(__file__)), "check-mutation.py"),
)
REPO = os.path.dirname(os.path.dirname(os.path.abspath(GATE)))
REAL_EQUIVALENTS = os.path.join(REPO, "tools", "mutation-equivalents.txt")


def _load():
    spec = importlib.util.spec_from_file_location("check_mutation_under_qa", GATE)
    mod = importlib.util.module_from_spec(spec)
    sys.modules["check_mutation_under_qa"] = mod
    spec.loader.exec_module(mod)
    return mod


cm = _load()

CB = "CONDITIONALS_BOUNDARY"
CN = "CONDITIONALS_NEGATION"

# The adjudicated code, and two other lines that put the same mutator's token
# at the same offsets but are not that code.
CODE = "if a > b && c > d {"
OTHER = "if a > b || c > d {"
WIDE = "if a >  b && c > d {"  # CODE with one interior space added
FIRST = CODE.index(">") + 1  # 6: the first `>`
SECOND = CODE.rindex(">") + 1  # 15: the second `>`

REASON = "Equivalent: the branch assigns the value the variable already holds."


def f_go(pkg="p", inner=CODE, outer=None, inner_indent="\t\t", outer_indent="\t",
         pad=0, eol="\n", trail=""):
    """A Go file whose function f holds `inner` at `inner_indent`, after `pad`
    inserted comment lines; function g holds `outer` when given."""
    lines = ["package " + pkg]
    lines += ["// inserted line %d" % i for i in range(pad)]
    lines += [
        "",
        "func f(a, b, c, d int) int {",
        "\tx := 0",
        "\tfor i := 0; i < 3; i++ {",
        inner_indent + inner + trail,
        "\t\t\tx += i",
        "\t\t}",
        "\t}",
        "\treturn x",
        "}",
    ]
    if outer is not None:
        lines += [
            "",
            "func g(a, b, c, d int) bool {",
            outer_indent + outer + trail,
            "\t\treturn true",
            "\t}",
            "\treturn false",
            "}",
        ]
    return (eol.join(lines) + eol).encode("utf-8")


def three_go(pkg="p"):
    """CODE three times, each copy at its own indentation (1, 2 and 9 bytes)."""
    return ("package %s\n\nfunc f(a, b, c, d int) bool {\n"
            "\t%s\n\t\treturn true\n\t}\n"
            "\tfor i := 0; i < 2; i++ {\n\t\t%s\n\t\t\treturn false\n\t\t}\n\t}\n"
            "\tswitch {\n\tdefault:\n\t        %s\n\t\t\treturn true\n\t\t}\n\t}\n"
            "\treturn false\n}\n" % (pkg, CODE, CODE, CODE)).encode("utf-8")


def write(root, rel, data):
    path = os.path.join(root, rel)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "wb") as fh:
        fh.write(data if isinstance(data, bytes) else data.encode("utf-8"))


def entry(pkg, file_, mutator, offset, copies, code, reason=REASON, nth=1):
    return "%s  %s  %s  offset=%d  nth=%d  copies=%d\n    code: %s\n    %s\n" % (
        pkg, file_, mutator, offset, nth, copies, code, reason)


def at(file_, code, offset, copy=1):
    """A locator: copy number `copy` (1 = topmost) of the lines of `file_`
    whose trimmed text is `code`, resolved when the fake gremlins runs."""
    return ("at", file_, code, offset, copy)


def _locate(root, pkg, loc):
    if isinstance(loc, str):
        return loc
    _, file_, code, offset, copy = loc
    pkg_dir = os.path.join(root, pkg.strip("./"))
    with open(os.path.join(pkg_dir, file_), "rb") as fh:
        raw_lines = fh.read().split(b"\n")
    want = code.encode("utf-8")
    seen = 0
    for i, raw in enumerate(raw_lines):
        stripped = raw.strip(b" \t\r")
        if stripped == want:
            seen += 1
            if seen == copy:
                indent = len(raw) - len(raw.lstrip(b" \t\r"))
                return "%s:%d:%d" % (file_, i + 1, indent + offset)
    raise AssertionError("fixture has no copy %d of %r in %s" % (copy, code, file_))


def gremlins_output(lived, timed_out, killed=(), timeouts_first=False):
    t = len(timed_out)
    k = 3 + t + len(killed)
    lines = ["KILLED".rjust(12) + " CONDITIONALS_NEGATION at k%d.go:1:1" % i for i in range(3 + t)]
    lines += ["KILLED".rjust(12) + " %s at %s" % (m, loc) for m, loc in killed]
    lived_lines = ["LIVED".rjust(12) + " %s at %s" % (m, loc) for m, loc in lived]
    to_lines = ["TIMED OUT".rjust(12) + " %s at %s" % (m, loc) for m, loc in timed_out]
    lines += (to_lines + lived_lines) if timeouts_first else (lived_lines + to_lines)
    lines += [
        "Mutation testing completed in 1 seconds",
        "Killed: %d, Lived: %d, Not covered: 0" % (k, len(lived)),
        "Timed out: %d, Not viable: 0, Skipped: 0" % t,
        "Test efficacy: 100.00%",
    ]
    return "\n".join(lines) + "\n"


class Result(object):
    def __init__(self, code, out, err, calls, before_run):
        self.code = code
        self.out = out
        self.err = err
        self.text = out + err
        self.calls = calls
        self.before_run = before_run


def gate(root, equivalents, plan, during=None, timeouts_first=False):
    """Run the gate hermetically. `plan` maps "./p/" to {"lived": [(mutator,
    loc)], "timed_out": [...], "killed": [...]}; `during(pkg)` edits the tree
    after the fake gremlins has read it, as a tree edited while gremlins runs."""
    eq = os.path.join(root, "equivalents.txt")
    write(root, "equivalents.txt", equivalents)
    out, err = io.StringIO(), io.StringIO()
    calls, before_run = [], []

    def runner(pkg, *args, **kwargs):
        if not calls:
            before_run.append(out.getvalue() + err.getvalue())
        calls.append(pkg)
        spec = plan[pkg]
        lived = [(m, _locate(root, pkg, loc)) for m, loc in spec.get("lived", [])]
        tos = [(m, _locate(root, pkg, loc)) for m, loc in spec.get("timed_out", [])]
        killed = [(m, _locate(root, pkg, loc)) for m, loc in spec.get("killed", [])]
        text = gremlins_output(lived, tos, killed, timeouts_first)
        if during is not None:
            during(pkg)
        return text

    code = cm.run(
        eq,
        packages=sorted(plan),
        runner=runner,
        out=out,
        err=err,
        root=root,
        free_bytes=500 * 1024 ** 3,
        cache_bytes=0,
    )
    return Result(code, out.getvalue(), err.getvalue(), calls,
                  before_run[0] if before_run else None)


HEADER = re.compile(
    r"^\s*(\S+)\s+(\S+)\s+([A-Z_]+)\s+offset=(-?\d+)\s+nth=(-?\d+)\s+copies=(-?\d+)\s*$")
CODE_LINE = re.compile(r"^\s*code: (.*)$")


def paste_suggestions(text):
    """Every (header fields, code, index of the header line) the gate printed."""
    lines = text.split("\n")
    found = []
    for i, line in enumerate(lines[:-1]):
        m = HEADER.match(line)
        c = CODE_LINE.match(lines[i + 1])
        if m and c:
            found.append((m.groups(), c.group(1), i))
    return found


def fields(text):
    return [(f, c) for f, c, _ in paste_suggestions(text)]


class Base(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.root = self._tmp.name

    def tearDown(self):
        self._tmp.cleanup()

    def entries(self, text):
        path = os.path.join(self.root, "parse-me.txt")
        write(self.root, "parse-me.txt", text)
        return cm.read_equivalents(path)

    def faulted(self, text):
        es = self.entries(text)
        return [e for e, _ in cm.entry_faults(es, root=self.root)]

    def assertPasses(self, r):
        self.assertEqual(r.code, 0, r.text)
        # D8: a clean run prints the clean-run phrase on stdout and exits 0.
        self.assertIn("zero unadjudicated survivors", r.out, r.text)

    def assertFails(self, r):
        # D8: any failure exits 1.
        self.assertEqual(r.code, 1, r.text)
        self.assertNotIn("zero unadjudicated survivors", r.out, r.text)


# ---------------------------------------------------------------- D5: format


class FormatTest(Base):
    # D5 and D15: the format with `nth` between `offset` and `copies`.
    def test_an_entry_reads_as_its_eight_fields(self):
        es = self.entries("# a comment\n\n" + entry("internal/x", "f.go", CB, FIRST, 3, CODE, nth=2))
        self.assertEqual(len(es), 1)
        e = es[0]
        self.assertEqual(
            (e.package, e.file, e.mutator, e.offset, e.nth, e.copies, e.code),
            ("internal/x", "f.go", CB, FIRST, 2, 3, CODE))
        self.assertIn(REASON, e.reason)

    # D15: "Each entry records `nth`, which copy of its code it names, counted
    # from the top of the file, and `nth` is part of the key."
    def test_a_header_without_nth_is_a_parse_error(self):
        with self.assertRaises(cm.EquivalentsError):
            self.entries("p  f.go  %s  offset=%d  copies=1\n    code: %s\n    %s\n" % (CB, FIRST, CODE, REASON))

    # D5: "An entry without its `code:` line, or without its reason, is a parse error."
    def test_an_entry_without_its_code_line_is_a_parse_error(self):
        with self.assertRaises(cm.EquivalentsError):
            self.entries("p  f.go  %s  offset=%d  nth=1  copies=1\n    %s\n" % (CB, FIRST, REASON))

    # D5: "An entry without its `code:` line, or without its reason, is a parse error."
    def test_an_entry_without_its_reason_is_a_parse_error_mid_file(self):
        text = ("p  f.go  %s  offset=%d  nth=1  copies=1\n    code: %s\n\n" % (CB, FIRST, CODE)
                + entry("p", "f.go", CB, SECOND, 1, CODE))
        with self.assertRaises(cm.EquivalentsError):
            self.entries(text)

    # D5: "An entry without its `code:` line, or without its reason, is a parse error."
    def test_an_entry_without_its_reason_is_a_parse_error_at_end_of_file(self):
        with self.assertRaises(cm.EquivalentsError):
            self.entries("p  f.go  %s  offset=%d  nth=1  copies=1\n    code: %s\n" % (CB, FIRST, CODE))

    # D5: "A comment is a line whose first character is `#`." and a missing reason is a parse error.
    def test_a_hash_in_column_one_is_a_comment_so_it_cannot_be_a_reason(self):
        text = "p  f.go  %s  offset=%d  nth=1  copies=1\n    code: %s\n# not a reason\n" % (CB, FIRST, CODE)
        with self.assertRaises(cm.EquivalentsError):
            self.entries(text)

    # D5: "A `#` anywhere else is text."
    def test_an_indented_hash_line_is_the_reason(self):
        es = self.entries(entry("p", "f.go", CB, FIRST, 1, CODE, reason="# a reason that starts with a hash"))
        self.assertEqual(len(es), 1)
        self.assertIn("# a reason that starts with a hash", es[0].reason)

    # D5: "A `#` anywhere else is text."
    def test_a_hash_inside_the_code_is_kept(self):
        code = 's := "#" + t'
        es = self.entries(entry("p", "f.go", "ARITHMETIC_BASE", code.index("+") + 1, 1, code))
        self.assertEqual(es[0].code, code)

    # D5: "A comment is a line whose first character is `#`."
    def test_comment_lines_between_entries_are_skipped(self):
        text = (entry("p", "f.go", CB, FIRST, 1, CODE) + "\n# between\n#\n\n"
                + entry("p", "f.go", CB, SECOND, 1, CODE))
        es = self.entries(text)
        self.assertEqual([e.offset for e in es], [FIRST, SECOND])

    # D5: "A Go package must be written as survivors carry it (`internal/x`, not
    # `./internal/x/`), or parsing refuses it and names the spelling to use."
    def test_a_package_spelled_as_a_path_is_refused_naming_the_spelling(self):
        for bad in ("./internal/x/", "./internal/x", "internal/x/"):
            with self.subTest(bad=bad):
                with self.assertRaises(cm.EquivalentsError) as ctx:
                    self.entries(entry(bad, "f.go", CB, FIRST, 1, CODE))
                message = str(ctx.exception).replace(bad, "<BAD>")
                self.assertIn("internal/x", message, str(ctx.exception))


# ---------------------------------------------------------------- D1: the key


class KeyTest(Base):
    # D1: "The line terminator is dropped, leading and trailing spaces, tabs and
    # CRs are removed, and the interior is kept byte for byte."
    def test_trimmed_drops_edge_spaces_tabs_and_crs_and_counts_the_indent(self):
        code, width = cm.trimmed(b" \t \tif a >  b {\t \r")
        self.assertEqual((code, width), (b"if a >  b {", 4))

    # D1: "It is the tool's column minus the width of the removed indentation."
    # D15: "`nth` is part of the key."
    def test_a_survivor_resolves_to_its_entrys_key(self):
        write(self.root, "p/f.go", f_go(inner_indent="\t \t"))
        e = self.entries(entry("p", "f.go", CB, SECOND, 1, CODE))[0]
        src = cm.package_source(self.root, "p")
        loc = _locate(self.root, "./p/", at("f.go", CODE, SECOND))
        self.assertEqual(loc, "f.go:6:18")
        self.assertEqual(cm.resolve(src, "p", loc, CB), cm.entry_key(e))

    # D15: "Each entry records `nth`, which copy of its code it names, counted
    # from the top of the file, and `nth` is part of the key."
    def test_each_copy_resolves_to_the_key_of_the_entry_naming_its_nth(self):
        write(self.root, "p/f.go", three_go())
        src = cm.package_source(self.root, "p")
        keys = [cm.resolve(src, "p", _locate(self.root, "./p/", at("f.go", CODE, FIRST, n)), CB)
                for n in (1, 2, 3)]
        self.assertEqual(len(set(keys)), 3, keys)
        for n in (1, 2, 3):
            with self.subTest(nth=n):
                e = self.entries(entry("p", "f.go", CB, FIRST, 3, CODE, nth=n))[0]
                self.assertEqual(keys[n - 1], cm.entry_key(e))

    # D1: "Re-indenting a line leaves its key unchanged, so it is still claimed."
    def test_reindenting_leaves_the_key_unchanged(self):
        keys = []
        for indent in ("\t\t", "        ", " \t   \t"):
            with self.subTest(indent=indent):
                write(self.root, "p/f.go", f_go(inner_indent=indent))
                src = cm.package_source(self.root, "p")
                loc = _locate(self.root, "./p/", at("f.go", CODE, FIRST))
                keys.append(cm.resolve(src, "p", loc, CB))
        self.assertEqual(len(set(keys)), 1, keys)
        self.assertIsNotNone(keys[0])

    # D1: "Changing whitespace inside the line, or editing a trailing comment on
    # it, changes the key and forces a re-judgment."
    def test_interior_whitespace_changes_the_key(self):
        write(self.root, "p/f.go", f_go(inner=CODE))
        k1 = cm.resolve(cm.package_source(self.root, "p"),
                        "p", _locate(self.root, "./p/", at("f.go", CODE, FIRST)), CB)
        write(self.root, "p/f.go", f_go(inner=WIDE))
        k2 = cm.resolve(cm.package_source(self.root, "p"),
                        "p", _locate(self.root, "./p/", at("f.go", WIDE, FIRST)), CB)
        self.assertNotEqual(k1, k2)

    # D4: `copies` is "the number of lines in its file whose code equals its own."
    def test_copies_counts_equal_lines_at_any_indent_and_not_longer_lines(self):
        data = f_go(inner=CODE, outer=CODE) + (
            "\nfunc h(a, b, c, d int) {\n\t" + CODE + " // trailing comment\n\t}\n"
            "\t} else " + CODE + "\n}\n").encode("utf-8")
        write(self.root, "p/f.go", data)
        self.assertEqual(cm.copies_in(cm.package_source(self.root, "p"), "f.go", CODE), 2)

    # D17: "The Go gate reads a package's source recursively, naming each file by
    # its path relative to the package."
    def test_package_source_names_subdirectory_files_by_their_relative_path(self):
        write(self.root, "p/f.go", f_go())
        write(self.root, "p/sub/x.go", "package sub\n\nfunc x(a, b int) bool {\n\t" + CODE + "\n\t}\n}\n")
        write(self.root, "p/sub/deeper/y.go", "package deeper\n\nfunc y() {}\n")
        src = cm.package_source(self.root, "p")
        self.assertEqual(sorted(src), ["f.go", "sub/deeper/y.go", "sub/x.go"])


# ------------------------------------------------- D6 / VTT-302: static check


class StaticCheckTest(Base):
    def setUp(self):
        super(StaticCheckTest, self).setUp()
        write(self.root, "p/f.go", f_go(inner=CODE, outer=CODE, outer_indent="    "))

    # VTT-302
    def test_copies_that_match_the_file_are_not_refused(self):
        self.assertEqual(self.faulted(entry("p", "f.go", CB, FIRST, 2, CODE, nth=1)), [])
        self.assertEqual(self.faulted(entry("p", "f.go", CB, FIRST, 2, CODE, nth=2)), [])

    # VTT-302
    def test_copies_below_the_count_in_the_file_is_refused(self):
        self.assertEqual(len(self.faulted(entry("p", "f.go", CB, FIRST, 1, CODE))), 1)

    # VTT-302
    def test_copies_above_the_count_in_the_file_is_refused(self):
        self.assertEqual(len(self.faulted(entry("p", "f.go", CB, FIRST, 3, CODE))), 1)

    # VTT-302
    def test_code_that_stands_nowhere_in_its_file_is_refused(self):
        self.assertEqual(len(self.faulted(entry("p", "f.go", CB, FIRST, 1, OTHER))), 1)

    # D6: "its file cannot be read"
    def test_an_entry_whose_file_cannot_be_read_is_refused(self):
        self.assertEqual(len(self.faulted(entry("p", "gone.go", CB, FIRST, 1, CODE))), 1)

    # D15: "Two entries now share a key only by duplication, and the static
    # check refuses that"
    def test_a_duplicated_entry_is_refused(self):
        two = "\n".join([entry("p", "f.go", CB, FIRST, 2, CODE, nth=1)] * 2)
        self.assertGreaterEqual(len(self.faulted(two)), 1)

    # D15: "Two entries now share a key only by duplication"
    def test_entries_on_two_copies_are_not_duplicates(self):
        both = entry("p", "f.go", CB, FIRST, 2, CODE, nth=1) + "\n" + entry("p", "f.go", CB, FIRST, 2, CODE, nth=2)
        self.assertEqual(self.faulted(both), [])

    # D15: "It also refuses an `nth` above `copies`."
    def test_an_nth_above_its_copies_is_refused(self):
        self.assertEqual(len(self.faulted(entry("p", "f.go", CB, FIRST, 2, CODE, nth=3))), 1)

    # D6: "its code starts like a comment"
    def test_code_that_starts_like_a_comment_is_refused(self):
        comments = ["// if a > b {", "/* a > b */", "* a > b"]
        body = "package p\n\nfunc k() {\n\t" + comments[0] + "\n\t" + comments[1] + \
               "\n\t/*\n\t " + comments[2] + "\n\t */\n}\n"
        write(self.root, "p/c.go", body)
        for code in comments:
            with self.subTest(code=code):
                self.assertEqual(
                    len(self.faulted(entry("p", "c.go", CB, code.index(">") + 1, 1, code))), 1)

    # D6: "the code at `offset` is not a token its mutator applies to", with
    # D6's table of tokens per mutator.
    def test_every_token_in_the_table_is_accepted_for_its_mutator(self):
        cases = [
            (CB, "_ = a <= b", "<="), (CB, "_ = a >= b", ">="),
            (CB, "_ = a < b", "<"), (CB, "_ = a > b", ">"),
            (CN, "_ = a == b", "=="), (CN, "_ = a != b", "!="),
            (CN, "_ = a <= b", "<="), (CN, "_ = a >= b", ">="),
            (CN, "_ = a < b", "<"), (CN, "_ = a > b", ">"),
            ("ARITHMETIC_BASE", "_ = a + b", "+"), ("ARITHMETIC_BASE", "_ = a - b", "-"),
            ("ARITHMETIC_BASE", "_ = a * b", "*"), ("ARITHMETIC_BASE", "_ = a / b", "/"),
            ("ARITHMETIC_BASE", "_ = a % b", "%"),
            ("INCREMENT_DECREMENT", "i++", "++"), ("INCREMENT_DECREMENT", "i--", "--"),
            ("INVERT_NEGATIVES", "_ = -a", "-"),
            ("INVERT_LOGICAL", "_ = ok && yes", "&&"), ("INVERT_LOGICAL", "_ = ok || yes", "||"),
        ]
        codes = sorted(set(c for _, c, _ in cases))
        write(self.root, "p/t.go",
              "package p\n\nfunc t() {\n" + "".join("\t" + c + "\n" for c in codes) + "}\n")
        for mutator, code, token in cases:
            with self.subTest(mutator=mutator, token=token):
                self.assertEqual(
                    self.faulted(entry("p", "t.go", mutator, code.index(token) + 1, 1, code)), [])

    # D6: "the code at `offset` is not a token its mutator applies to"
    def test_an_offset_that_is_not_its_mutators_token_is_refused(self):
        cases = [
            (CB, "_ = a == b", "=="), (CN, "_ = a + b", "+"),
            ("ARITHMETIC_BASE", "_ = a < b", "<"), ("INCREMENT_DECREMENT", "_ = a + b", "+"),
            ("INVERT_NEGATIVES", "_ = a + b", "+"), ("INVERT_LOGICAL", "_ = a != b", "!="),
            (CB, "_ = a > b", "a"), (CN, "_ = a == b", "_ ="),
        ]
        codes = sorted(set(c for _, c, _ in cases))
        write(self.root, "p/t.go",
              "package p\n\nfunc t() {\n" + "".join("\t" + c + "\n" for c in codes) + "}\n")
        for mutator, code, token in cases:
            with self.subTest(mutator=mutator, code=code, token=token):
                offset = code.index(token) + 1
                if token == "_ =":
                    offset = code.index("=") + 1
                self.assertEqual(len(self.faulted(entry("p", "t.go", mutator, offset, 1, code))), 1)

    # D1: "gremlins counts in bytes", and D6's token rule.
    def test_offset_counts_bytes_not_characters(self):
        code = 'if s != "é" && a > b {'
        write(self.root, "p/u.go", "package p\n\nfunc u() {\n\t" + code + "\n\t}\n}\n")
        byte_offset = code.encode("utf-8").index(b">") + 1
        self.assertEqual(byte_offset, code.index(">") + 2)
        self.assertEqual(self.faulted(entry("p", "u.go", CB, byte_offset, 1, code)), [])

    # D6: "its mutator is unknown (fail closed)."
    def test_an_unknown_mutator_is_refused(self):
        self.assertEqual(len(self.faulted(entry("p", "f.go", "NOT_A_MUTATOR", FIRST, 2, CODE))), 1)

    # D17: an entry names a subdirectory's file by its path relative to the package.
    def test_a_subdirectory_file_is_counted_on_its_own(self):
        write(self.root, "p/x.go", "package p\n\nfunc x(a, b int) bool {\n\tif a > b {\n\t}\n}\n")
        write(self.root, "p/sub/x.go", "package sub\n\nfunc x(a, b int) bool {\n\t\tif a > b {\n\t}\n}\n")
        self.assertEqual(self.faulted(entry("p", "x.go", CB, 6, 1, "if a > b {")), [])
        self.assertEqual(self.faulted(entry("p", "sub/x.go", CB, 6, 1, "if a > b {")), [])

    # VTT-302; D6 and D15, applied to the real file and tree; ticket Done 8:
    # "`task check` whole is green."
    def test_the_real_adjudication_file_passes_the_static_check(self):
        es = cm.read_equivalents(REAL_EQUIVALENTS)
        self.assertGreater(len(es), 0)
        self.assertEqual(cm.entry_faults(es, root=REPO), [])

    # VTT-302, D4, D6 and D15, checked by this test's own reading of the tree.
    def test_the_real_adjudication_file_agrees_with_an_independent_count(self):
        table = {
            CB: ["<=", ">=", "<", ">"], CN: ["==", "!=", "<=", ">=", "<", ">"],
            "ARITHMETIC_BASE": ["+", "-", "*", "/", "%"], "INCREMENT_DECREMENT": ["++", "--"],
            "INVERT_NEGATIVES": ["-"], "INVERT_LOGICAL": ["&&", "||"],
        }
        problems, keys = [], set()
        for e in cm.read_equivalents(REAL_EQUIVALENTS):
            with open(os.path.join(REPO, e.package, e.file), "rb") as fh:
                lines = fh.read().split(b"\n")
            want = e.code.encode("utf-8")
            n = sum(1 for raw in lines if raw.strip(b" \t\r") == want)
            if n != e.copies:
                problems.append((e.package, e.file, e.code, "copies", n, e.copies))
            if not 1 <= e.nth <= e.copies:
                problems.append((e.package, e.file, e.code, "nth", e.nth, e.copies))
            key = (e.package, e.file, e.mutator, e.offset, e.nth, e.code)
            if key in keys:
                problems.append((e.package, e.file, e.code, "duplicate"))
            keys.add(key)
            if e.code.startswith(("//", "/*", "*")):
                problems.append((e.package, e.file, e.code, "comment"))
            rest = want[e.offset - 1:]
            if not any(rest.startswith(t.encode()) for t in table[e.mutator]):
                problems.append((e.package, e.file, e.code, "token", e.offset))
        self.assertEqual(problems, [])


# --------------------------------------------------------- run: static check


class RunStaticTest(Base):
    # VTT-302; D6: "It runs before the mutation run and, like today, it is
    # reported and carried rather than returned on."
    def test_a_copies_refusal_is_reported_before_the_run_and_the_run_goes_ahead(self):
        write(self.root, "p/f.go", f_go(inner=CODE, outer=CODE))
        plan = {"./p/": {"lived": [(CB, at("f.go", CODE, FIRST, 1)), (CB, at("f.go", CODE, FIRST, 2))]}}
        good = gate(self.root, entry("p", "f.go", CB, FIRST, 2, CODE, nth=1) + "\n"
                    + entry("p", "f.go", CB, FIRST, 2, CODE, nth=2), plan)
        self.assertPasses(good)
        bad = gate(self.root, entry("p", "f.go", CB, FIRST, 3, CODE, nth=1) + "\n"
                   + entry("p", "f.go", CB, FIRST, 3, CODE, nth=2), plan)
        self.assertFails(bad)
        self.assertEqual(bad.calls, ["./p/"])
        self.assertNotEqual(bad.before_run, good.before_run)
        self.assertGreater(len(bad.before_run), len(good.before_run))

    # D6: an entry the static check refuses is not also told to remove the entry.
    def test_a_refused_entry_is_not_also_told_to_remove_the_entry(self):
        write(self.root, "p/f.go", f_go(inner=CODE, outer=CODE))
        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE), {"./p/": {}})
        self.assertFails(r)
        self.assertNotIn("remove the entry", r.text)

    # D15: the static check refuses a duplicate; D6: the run goes ahead, and a
    # refused entry is not also told to remove the entry.
    def test_a_duplicated_entry_fails_the_run_and_is_not_told_to_remove_itself(self):
        write(self.root, "p/f.go", f_go(inner=CODE, outer=CODE))
        dup = "\n".join([entry("p", "f.go", CB, FIRST, 2, CODE, nth=1)] * 2)
        r = gate(self.root, dup, {"./p/": {"lived": [(CB, at("f.go", CODE, FIRST, 1))]}})
        self.assertFails(r)
        self.assertEqual(r.calls, ["./p/"])
        self.assertNotIn("remove the entry", r.text)

    # D15: "It also refuses an `nth` above `copies`."; D6: the run goes ahead.
    def test_an_nth_above_its_copies_fails_the_run(self):
        write(self.root, "p/f.go", f_go(inner=CODE, outer=CODE))
        r = gate(self.root, entry("p", "f.go", CB, FIRST, 2, CODE, nth=3), {"./p/": {}})
        self.assertFails(r)
        self.assertEqual(r.calls, ["./p/"])

    # D6: "its mutator is unknown (fail closed)."; D6: the run goes ahead; D8: exit 1.
    def test_an_unknown_mutator_fails_the_run(self):
        write(self.root, "p/f.go", f_go())
        r = gate(self.root, entry("p", "f.go", "NOT_A_MUTATOR", FIRST, 1, CODE), {"./p/": {}})
        self.assertFails(r)
        self.assertEqual(r.calls, ["./p/"])

    # D5: "An entry without its `code:` line, or without its reason, is a parse
    # error."; D8: any failure exits 1.
    def test_an_unparseable_file_fails_the_run(self):
        write(self.root, "p/f.go", f_go())
        try:
            r = gate(self.root, "p  f.go  %s  offset=%d  nth=1  copies=1\n    code: %s\n" % (CB, FIRST, CODE),
                     {"./p/": {}})
        except cm.EquivalentsError as exc:
            self.fail("run raised instead of exiting 1: %s" % exc)
        self.assertFails(r)


# ------------------------------------------------------------- run: matching


class ClaimTest(Base):
    # VTT-298; D8: a clean run exits 0.
    def test_a_survivor_on_its_entrys_code_is_claimed(self):
        write(self.root, "p/f.go", f_go())
        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE),
                 {"./p/": {"lived": [(CB, at("f.go", CODE, FIRST))]}})
        self.assertPasses(r)

    # VTT-298; ticket Done 2: "the gate exits 0 without printing `ADJUDICATION MOVED`"
    def test_a_survivor_moved_down_by_inserted_lines_is_still_claimed(self):
        write(self.root, "p/f.go", f_go(pad=7))
        loc = _locate(self.root, "./p/", at("f.go", CODE, FIRST))
        self.assertEqual(loc, "f.go:13:8")
        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE), {"./p/": {"lived": [(CB, loc)]}})
        self.assertPasses(r)
        self.assertNotIn("ADJUDICATION MOVED", r.text)

    # VTT-298
    def test_a_survivor_moved_up_by_removed_lines_is_still_claimed(self):
        data = f_go().replace(b"\tx := 0\n\tfor i := 0; i < 3; i++ {\n", b"")
        write(self.root, "p/f.go", data)
        loc = _locate(self.root, "./p/", at("f.go", CODE, FIRST))
        self.assertEqual(loc, "f.go:4:8")
        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE), {"./p/": {"lived": [(CB, loc)]}})
        self.assertPasses(r)

    # VTT-298; D1: "Re-indenting a line leaves its key unchanged, so it is still claimed."
    def test_a_reindented_survivor_is_still_claimed(self):
        write(self.root, "p/f.go", f_go(inner_indent="    \t  ", pad=2))
        loc = _locate(self.root, "./p/", at("f.go", CODE, SECOND))
        self.assertEqual(loc, "f.go:8:22")
        r = gate(self.root, entry("p", "f.go", CB, SECOND, 1, CODE), {"./p/": {"lived": [(CB, loc)]}})
        self.assertPasses(r)

    # D1: "The line terminator is dropped, leading and trailing spaces, tabs and
    # CRs are removed"
    def test_crlf_and_trailing_blanks_are_not_part_of_the_code(self):
        write(self.root, "p/f.go", f_go(eol="\r\n", trail=" \t "))
        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE),
                 {"./p/": {"lived": [(CB, at("f.go", CODE, FIRST))]}})
        self.assertPasses(r)

    # D1: "gremlins counts in bytes"
    def test_a_survivor_after_a_multibyte_character_is_claimed_at_its_byte_offset(self):
        code = 'if s != "é" && a > b {'
        write(self.root, "p/f.go", f_go(inner=code))
        offset = code.encode("utf-8").index(b">") + 1
        r = gate(self.root, entry("p", "f.go", CB, offset, 1, code),
                 {"./p/": {"lived": [(CB, at("f.go", code, offset))]}})
        self.assertPasses(r)

    # VTT-299; ticket Done 3: "A survivor at an entry's position whose code is
    # not the entry's is not claimed, and the entry is reported."
    def test_a_survivor_on_other_code_at_the_entrys_old_position_is_not_claimed(self):
        write(self.root, "p/f.go", f_go(inner=CODE))
        old = _locate(self.root, "./p/", at("f.go", CODE, FIRST))
        write(self.root, "p/f.go", f_go(inner=OTHER, outer=CODE))
        self.assertEqual(_locate(self.root, "./p/", at("f.go", OTHER, FIRST)), old)
        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE), {"./p/": {"lived": [(CB, old)]}})
        self.assertFails(r)
        self.assertIn("not adjudicated", r.text)
        self.assertIn("no longer survives", r.text)

    # VTT-299; VTT-302 (the entry is reported); D8: "not adjudicated"
    def test_a_survivor_on_edited_code_at_the_old_position_is_not_claimed(self):
        edited = "if a >= b && c > d {"
        write(self.root, "p/f.go", f_go(inner=edited))
        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE),
                 {"./p/": {"lived": [(CB, at("f.go", edited, FIRST))]}})
        self.assertFails(r)
        self.assertIn("not adjudicated", r.text)
        self.assertEqual(len(self.faulted(entry("p", "f.go", CB, FIRST, 1, CODE))), 1)

    # VTT-299; D1: "Changing whitespace inside the line ... changes the key"
    def test_a_survivor_on_code_differing_by_interior_whitespace_is_not_claimed(self):
        write(self.root, "p/f.go", f_go(inner=WIDE, outer=CODE))
        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE),
                 {"./p/": {"lived": [(CB, at("f.go", WIDE, FIRST))]}})
        self.assertFails(r)
        self.assertIn("not adjudicated", r.text)

    # VTT-299; ticket Done 4: "a survivor of the entry's mutator on another
    # statement of the same file"
    def test_a_survivor_on_another_statement_of_the_file_is_not_claimed(self):
        write(self.root, "p/f.go", f_go())
        loop = "for i := 0; i < 3; i++ {"
        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE),
                 {"./p/": {"lived": [(CB, at("f.go", loop, loop.index("<") + 1))]}})
        self.assertFails(r)
        self.assertIn("not adjudicated", r.text)
        self.assertIn("no longer survives", r.text)

    # VTT-298; ticket Done 4: "a survivor of another mutator at the entry's code"
    def test_a_survivor_of_another_mutator_on_the_entrys_code_is_not_claimed(self):
        write(self.root, "p/f.go", f_go())
        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE),
                 {"./p/": {"lived": [(CN, at("f.go", CODE, FIRST))]}})
        self.assertFails(r)
        self.assertIn("not adjudicated", r.text)
        self.assertIn("no longer survives", r.text)

    # Ticket Done 4: "two mutants of one mutator on one line, as two claims"
    def test_two_mutants_of_one_mutator_on_one_line_are_two_claims(self):
        write(self.root, "p/f.go", f_go(pad=3))
        eq = entry("p", "f.go", CB, FIRST, 1, CODE) + "\n" + entry("p", "f.go", CB, SECOND, 1, CODE)
        r = gate(self.root, eq, {"./p/": {"lived": [(CB, at("f.go", CODE, FIRST)),
                                                   (CB, at("f.go", CODE, SECOND))]}})
        self.assertPasses(r)

    # VTT-299; D1: the key holds `offset`.
    def test_an_entry_does_not_claim_the_other_mutant_on_its_line(self):
        write(self.root, "p/f.go", f_go())
        r = gate(self.root, entry("p", "f.go", CB, SECOND, 1, CODE),
                 {"./p/": {"lived": [(CB, at("f.go", CODE, FIRST))]}})
        self.assertFails(r)
        self.assertIn("not adjudicated", r.text)
        self.assertIn("no longer survives", r.text)

    # D3: "Matching runs per package (the key holds the package)"
    def test_an_entry_does_not_claim_a_survivor_in_another_package(self):
        write(self.root, "p/f.go", f_go("p"))
        write(self.root, "q/f.go", f_go("q"))
        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE),
                 {"./p/": {}, "./q/": {"lived": [(CB, at("f.go", CODE, FIRST))]}})
        self.assertFails(r)
        self.assertIn("not adjudicated", r.text)
        self.assertIn("no longer survives", r.text)

    # VTT-298; D3: "Matching runs per package (the key holds the package)"
    def test_entries_in_two_packages_claim_their_own_survivors(self):
        write(self.root, "p/f.go", f_go("p"))
        write(self.root, "q/f.go", f_go("q", pad=4))
        eq = entry("p", "f.go", CB, FIRST, 1, CODE) + "\n" + entry("q", "f.go", CB, FIRST, 1, CODE)
        r = gate(self.root, eq, {"./p/": {"lived": [(CB, at("f.go", CODE, FIRST))]},
                                 "./q/": {"lived": [(CB, at("f.go", CODE, FIRST))]}})
        self.assertPasses(r)


# ------------------------------------------------ D15: copies and their nth


class CopiesTest(Base):
    def setUp(self):
        super(CopiesTest, self).setUp()
        write(self.root, "p/f.go", f_go(inner=CODE, outer=CODE))
        self.a = at("f.go", CODE, FIRST, 1)
        self.b = at("f.go", CODE, FIRST, 2)

    def e(self, nth):
        return entry("p", "f.go", CB, FIRST, 2, CODE, nth=nth)

    # D15: an entry on one copy never claims a mutant on another copy. The
    # judged copy's mutant is killed and the unjudged copy's survives.
    def test_one_entry_on_two_identical_guards_does_not_claim_the_unjudged_copy(self):
        r = gate(self.root, self.e(1), {"./p/": {"killed": [(CB, self.a)], "lived": [(CB, self.b)]}})
        self.assertFails(r)
        self.assertIn("not adjudicated", r.text)
        self.assertIn("no longer survives", r.text)
        self.assertEqual(fields(r.text), [(("p", "f.go", CB, str(FIRST), "2", "2"), CODE)], r.text)

    # D15: an entry on one copy never claims a mutant on another copy.
    def test_an_entry_naming_the_second_copy_does_not_claim_the_first(self):
        r = gate(self.root, self.e(2), {"./p/": {"killed": [(CB, self.b)], "lived": [(CB, self.a)]}})
        self.assertFails(r)
        self.assertIn("not adjudicated", r.text)
        self.assertIn("no longer survives", r.text)
        self.assertEqual(fields(r.text), [(("p", "f.go", CB, str(FIRST), "1", "2"), CODE)], r.text)

    # VTT-299; D15; ticket Done 4: "a second copy of an adjudicated line in the
    # same file: one entry claims one survivor, and the other survivor is
    # reported unadjudicated"
    def test_one_entry_claims_its_own_copy_and_the_other_copy_is_unadjudicated(self):
        r = gate(self.root, self.e(1), {"./p/": {"lived": [(CB, self.a), (CB, self.b)]}})
        self.assertFails(r)
        self.assertIn("not adjudicated", r.text)
        self.assertNotIn("no longer survives", r.text)
        self.assertEqual(fields(r.text), [(("p", "f.go", CB, str(FIRST), "2", "2"), CODE)], r.text)

    # VTT-1376; D15; D3: "Any entries still left over are stale."
    def test_entries_on_two_copies_and_one_survivor_leave_one_stale(self):
        r = gate(self.root, self.e(1) + "\n" + self.e(2), {"./p/": {"lived": [(CB, self.b)]}})
        self.assertFails(r)
        self.assertNotIn("not adjudicated", r.text)
        self.assertEqual(r.text.count("no longer survives"), 1, r.text)

    # VTT-298, VTT-300; D15
    def test_entries_on_two_copies_claim_survivors_on_both(self):
        r = gate(self.root, self.e(1) + "\n" + self.e(2),
                 {"./p/": {"lived": [(CB, self.a), (CB, self.b)]}})
        self.assertPasses(r)

    # D15 counted on three copies at three indentations: nth counts from the top.
    def test_entries_claim_the_copies_their_nth_names_among_three(self):
        write(self.root, "p/f.go", three_go())
        eq = "\n".join(entry("p", "f.go", CB, SECOND, 3, CODE, nth=n) for n in (1, 3))
        ok = gate(self.root, eq, {"./p/": {"lived": [(CB, at("f.go", CODE, SECOND, 1)),
                                                    (CB, at("f.go", CODE, SECOND, 3))]}})
        self.assertPasses(ok)
        r = gate(self.root, eq, {"./p/": {"lived": [(CB, at("f.go", CODE, SECOND, n)) for n in (1, 2, 3)]}})
        self.assertFails(r)
        self.assertNotIn("no longer survives", r.text)
        self.assertEqual(fields(r.text), [(("p", "f.go", CB, str(SECOND), "2", "3"), CODE)], r.text)

    # D3: "Entries left over claim up to that many timed-out mutants."; D15; VTT-1376
    def test_an_entry_on_the_other_copy_claims_its_timed_out_mutant(self):
        r = gate(self.root, self.e(1) + "\n" + self.e(2),
                 {"./p/": {"lived": [(CB, self.a)], "timed_out": [(CB, self.b)]}})
        self.assertPasses(r)

    # D3: "Any entries still left over are stale."; D15; VTT-1376
    def test_an_entry_left_over_after_the_timeouts_is_stale(self):
        r = gate(self.root, self.e(1) + "\n" + self.e(2), {"./p/": {"timed_out": [(CB, self.a)]}})
        self.assertFails(r)
        self.assertNotIn("not adjudicated", r.text)
        self.assertEqual(r.text.count("no longer survives"), 1, r.text)

    # D15: an entry on one copy never claims a mutant on another copy; VTT-1376
    def test_a_timeout_on_the_other_copy_leaves_the_entry_stale(self):
        r = gate(self.root, self.e(1), {"./p/": {"timed_out": [(CB, self.b)]}})
        self.assertFails(r)
        self.assertIn("no longer survives", r.text)
        self.assertNotIn("not adjudicated", r.text)

    # D3: "Survivors are matched before timeouts because a timeout is not an
    # evaluation"; D15: a timeout on the unjudged copy disturbs nothing.
    def test_a_timeout_on_the_unjudged_copy_does_not_disturb_the_entrys_claim(self):
        r = gate(self.root, self.e(2),
                 {"./p/": {"lived": [(CB, self.b)], "timed_out": [(CB, self.a)]}},
                 timeouts_first=True)
        self.assertPasses(r)

    # VTT-1376: an adjudication that claims a timed-out mutant does not fail.
    def test_an_entry_whose_only_mutant_timed_out_is_not_stale(self):
        r = gate(self.root, self.e(1), {"./p/": {"timed_out": [(CB, self.a)]}})
        self.assertPasses(r)

    # D3: "a timeout is not an evaluation", so it is never unadjudicated.
    def test_a_timed_out_mutant_without_an_entry_is_not_unadjudicated(self):
        r = gate(self.root, "# no entries\n", {"./p/": {"timed_out": [(CB, self.a)]}})
        self.assertPasses(r)
        self.assertNotIn("not adjudicated", r.text)

    # VTT-1376; D8: "no longer survives"
    def test_an_entry_with_no_mutant_on_its_code_fails_as_stale(self):
        r = gate(self.root, self.e(1), {"./p/": {}})
        self.assertFails(r)
        self.assertIn("no longer survives", r.text)

    # VTT-300; D3's counting per key, and D15, at the unit level (claims()
    # shape taken from probing: survivors as [(key, label)]; returns
    # (claimed labels, unadjudicated, stale entries)).
    def test_claims_counts_per_key_with_nth_in_the_key(self):
        src = cm.package_source(self.root, "p")
        ka = cm.resolve(src, "p", _locate(self.root, "./p/", self.a), CB)
        kb = cm.resolve(src, "p", _locate(self.root, "./p/", self.b), CB)
        self.assertNotEqual(ka, kb)
        one = self.entries(self.e(1))
        both = self.entries(self.e(1) + "\n" + self.e(2))
        dup = self.entries(self.e(1) + "\n" + self.e(1))
        claimed, unadj, stale = cm.claims(one, [(ka, "A"), (kb, "B")], [])
        self.assertEqual((claimed, [l for _, l in unadj], len(stale)), (["A"], ["B"], 0))
        claimed, unadj, stale = cm.claims(one, [(kb, "B")], [])
        self.assertEqual((claimed, [l for _, l in unadj], len(stale)), ([], ["B"], 1))
        claimed, unadj, stale = cm.claims(both, [(kb, "B")], [])
        self.assertEqual((claimed, len(unadj), len(stale)), (["B"], 0, 1))
        claimed, unadj, stale = cm.claims(one, [(ka, "S")], [(ka, "T")])
        self.assertEqual((claimed, len(unadj), len(stale)), (["S"], 0, 0))
        claimed, unadj, stale = cm.claims(dup, [(ka, "S")], [(ka, "T")])
        self.assertEqual((len(unadj), len(stale)), (0, 0))
        claimed, unadj, stale = cm.claims(dup, [(ka, "S")], [])
        self.assertEqual((len(unadj), len(stale)), (0, 1))


# ------------------------------------------------- D17: ungated subdirectories


class SubdirectoryTest(Base):
    def setUp(self):
        super(SubdirectoryTest, self).setUp()
        write(self.root, "p/f.go", f_go())
        self.guard = "if a > b {"
        write(self.root, "p/sub/x.go",
              "package sub\n\nfunc x(a, b int) bool {\n\t\t" + self.guard + "\n\t\treturn true\n\t}\n\treturn false\n}\n")
        write(self.root, "p/sub/deeper/y.go",
              "package deeper\n\nfunc y(a, b int) bool {\n\t" + self.guard + "\n\t\treturn true\n\t}\n\treturn false\n}\n")

    # D17: "The Go gate reads a package's source recursively, naming each file by
    # its path relative to the package."
    def test_a_survivor_in_an_ungated_subdirectory_is_claimed_by_an_entry_naming_its_path(self):
        eq = entry("p", "sub/x.go", CB, 6, 1, self.guard) + "\n" + entry("p", "sub/deeper/y.go", CB, 6, 1, self.guard)
        r = gate(self.root, eq, {"./p/": {"lived": [(CB, at("sub/x.go", self.guard, 6)),
                                                   (CB, at("sub/deeper/y.go", self.guard, 6))]}})
        self.assertPasses(r)

    # D17, and VTT-298 (the entry names its file).
    def test_an_entry_naming_the_bare_file_does_not_claim_a_survivor_in_the_subdirectory(self):
        write(self.root, "p/x.go", "package p\n\nfunc x(a, b int) bool {\n\t\t" + self.guard + "\n\t}\n\treturn false\n}\n")
        r = gate(self.root, entry("p", "x.go", CB, 6, 1, self.guard),
                 {"./p/": {"lived": [(CB, at("sub/x.go", self.guard, 6))]}})
        self.assertFails(r)
        self.assertIn("not adjudicated", r.text)
        self.assertIn("no longer survives", r.text)

    # VTT-303 and D17: a subdirectory's file is part of the source the run measured.
    def test_a_subdirectory_file_edited_during_the_run_is_read_as_it_stood_before(self):
        def during(pkg):
            write(self.root, "p/sub/x.go", "package sub\n\n// edited\n// while\n// gremlins\n// ran\n")

        r = gate(self.root, entry("p", "sub/x.go", CB, 6, 1, self.guard),
                 {"./p/": {"lived": [(CB, at("sub/x.go", self.guard, 6))]}}, during=during)
        self.assertPasses(r)

    # D17, D19: the printed entry names the subdirectory file by its path.
    def test_an_unadjudicated_survivor_in_a_subdirectory_is_printed_with_its_path(self):
        r = gate(self.root, "# none\n", {"./p/": {"lived": [(CB, at("sub/x.go", self.guard, 6))]}})
        self.assertFails(r)
        self.assertEqual(fields(r.text), [(("p", "sub/x.go", CB, "6", "1", "1"), self.guard)], r.text)


# ------------------------------------------- D18: a column that names no code


class ColumnTest(Base):
    def setUp(self):
        super(ColumnTest, self).setUp()
        write(self.root, "p/f.go", f_go(trail="  \t"))
        self.line = int(_locate(self.root, "./p/", at("f.go", CODE, FIRST)).split(":")[1])
        self.indent = 2

    def survivor_at(self, col):
        return gate(self.root, "# none\n", {"./p/": {"lived": [(CB, "f.go:%d:%d" % (self.line, col))]}})

    # D18; VTT-304
    def test_a_column_in_the_indentation_is_unreadable(self):
        for col in (1, self.indent):
            with self.subTest(col=col):
                r = self.survivor_at(col)
                self.assertFails(r)
                self.assertEqual(fields(r.text), [], r.text)

    # D18 (boundary): the first byte of the code names code; D8 prints it.
    def test_the_first_column_of_the_code_is_readable(self):
        r = self.survivor_at(self.indent + 1)
        self.assertFails(r)
        self.assertEqual(fields(r.text), [(("p", "f.go", CB, "1", "1", "1"), CODE)], r.text)

    # D18; VTT-304
    def test_a_column_past_the_end_of_the_trimmed_line_is_unreadable(self):
        for col in (self.indent + len(CODE) + 1, self.indent + len(CODE) + 3, 80):
            with self.subTest(col=col):
                r = self.survivor_at(col)
                self.assertFails(r)
                self.assertEqual(fields(r.text), [], r.text)

    # D18 (boundary): the last byte of the code names code; D8 prints it.
    def test_the_last_column_of_the_code_is_readable(self):
        r = self.survivor_at(self.indent + len(CODE))
        self.assertFails(r)
        self.assertEqual(fields(r.text), [(("p", "f.go", CB, str(len(CODE)), "1", "1"), CODE)], r.text)


# ----------------------------------------------------------- D8, D19: messages


class MessageTest(Base):
    # D8: "An unadjudicated survivor is printed with the entry header and
    # `code:` line ready to paste, `copies` included."; plan, also ruled: "the
    # printed entry is ready to paste, with the header in column 1."; D19.
    def test_the_printed_block_pasted_verbatim_with_its_reason_written_claims_the_survivor(self):
        write(self.root, "p/f.go", three_go())
        plan = {"./p/": {"lived": [(CB, at("f.go", CODE, SECOND, 2))]}}
        r = gate(self.root, "# nothing adjudicated\n", plan)
        self.assertFails(r)
        self.assertIn("not adjudicated", r.text)
        found = paste_suggestions(r.text)
        self.assertEqual([(f, c) for f, c, _ in found],
                         [(("p", "f.go", CB, str(SECOND), "2", "3"), CODE)], r.text)
        lines = r.text.split("\n")
        i = found[0][2]
        header, code_line, placeholder = lines[i], lines[i + 1], lines[i + 2]
        self.assertEqual(header, header.lstrip(), "header not in column 1: %r" % header)
        self.assertTrue(code_line.startswith("    code: ") and code_line[4] != " ", repr(code_line))
        self.assertTrue(placeholder.startswith("    ") and placeholder[4] not in " \t", repr(placeholder))
        pasted = header + "\n" + code_line + "\n" + placeholder[:4] + REASON + "\n"
        again = gate(self.root, pasted, plan)
        self.assertPasses(again)


# ----------------------------------------------- VTT-303 / D2: source measured


class MeasuredSourceTest(Base):
    # VTT-303
    def test_code_edited_at_the_survivors_line_during_the_run_does_not_unclaim_it(self):
        write(self.root, "p/f.go", f_go(inner=CODE))

        def during(pkg):
            write(self.root, "p/f.go", f_go(inner=OTHER))

        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE),
                 {"./p/": {"lived": [(CB, at("f.go", CODE, FIRST))]}}, during=during)
        self.assertPasses(r)

    # VTT-303
    def test_code_edited_into_the_survivors_line_during_the_run_does_not_claim_it(self):
        write(self.root, "p/f.go", f_go(inner=OTHER, outer=CODE))

        def during(pkg):
            write(self.root, "p/f.go", f_go(inner=CODE, outer=OTHER))

        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE),
                 {"./p/": {"lived": [(CB, at("f.go", OTHER, FIRST))]}}, during=during)
        self.assertFails(r)
        self.assertIn("not adjudicated", r.text)

    # VTT-303
    def test_lines_inserted_above_the_survivor_during_the_run_do_not_move_it(self):
        write(self.root, "p/f.go", f_go())

        def during(pkg):
            write(self.root, "p/f.go", f_go(pad=5))

        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE),
                 {"./p/": {"lived": [(CB, at("f.go", CODE, FIRST))]}}, during=during)
        self.assertPasses(r)

    # VTT-303; D2: "Go reads it from the package's `.go` files, read
    # immediately before gremlins is invoked for that package."
    def test_a_file_deleted_during_the_run_is_read_as_it_stood_before(self):
        write(self.root, "p/f.go", f_go())

        def during(pkg):
            os.remove(os.path.join(self.root, "p", "f.go"))

        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE),
                 {"./p/": {"lived": [(CB, at("f.go", CODE, FIRST))]}}, during=during)
        self.assertPasses(r)

    # D2: "Go reads it from the package's `.go` files, read immediately before
    # gremlins is invoked for that package."
    def test_each_package_is_read_immediately_before_its_own_run(self):
        write(self.root, "p/f.go", f_go("p"))
        write(self.root, "q/f.go", f_go("q"))
        pads = {"p": 0, "q": 0}

        def during(pkg):
            # gremlins for one package edits the other package's file.
            for other in ("p", "q"):
                if "./%s/" % other != pkg:
                    pads[other] += 6
                    write(self.root, other + "/f.go", f_go(other, pad=pads[other]))

        eq = entry("p", "f.go", CB, FIRST, 1, CODE) + "\n" + entry("q", "f.go", CB, FIRST, 1, CODE)
        r = gate(self.root, eq, {"./p/": {"lived": [(CB, at("f.go", CODE, FIRST))]},
                                 "./q/": {"lived": [(CB, at("f.go", CODE, FIRST))]}},
                 during=during)
        self.assertEqual(sorted(r.calls), ["./p/", "./q/"])
        self.assertPasses(r)


# --------------------------------------------- VTT-304 / D2: unreadable code


class UnreadableTest(Base):
    # VTT-304; D2: "A survivor whose file or line cannot be read fails the gate (fail closed)."
    def test_a_survivor_past_the_end_of_its_file_fails_the_gate(self):
        write(self.root, "p/f.go", f_go())
        r = gate(self.root, "# none\n", {"./p/": {"lived": [(CB, "f.go:99:8")]}})
        self.assertFails(r)

    # VTT-304; D2: "A survivor whose file or line cannot be read fails the gate (fail closed)."
    def test_a_survivor_in_a_file_that_does_not_exist_fails_the_gate(self):
        write(self.root, "p/f.go", f_go())
        r = gate(self.root, "# none\n", {"./p/": {"lived": [(CB, "gone.go:6:8")]}})
        self.assertFails(r)

    # VTT-304
    def test_an_unreadable_survivor_fails_even_beside_a_claimed_one(self):
        write(self.root, "p/f.go", f_go())
        r = gate(self.root, entry("p", "f.go", CB, FIRST, 1, CODE),
                 {"./p/": {"lived": [(CB, at("f.go", CODE, FIRST)), (CB, "gone.go:6:8")]}})
        self.assertFails(r)


# The gate's two runs. Derived from
# docs/superpowers/specs/2026-12-29-the-go-mutation-gate-judges-what-a-branch-changed-design.md,
# the requirement rows VTT-1376..VTT-1386, and the table "What each run stops
# and keeps judging" and decisions D4-D6, D8 and D13-D15 of
# docs/superpowers/plans/2026-12-29-the-go-mutation-gate-judges-what-a-branch-changed.md.

# line 4: `\tif a > 1 {`      -> `>` at column 7, offset 6
# line 5: `\t\treturn a + 1`  -> `+` at column 12, offset 10
SRC = ("package %s\n\nfunc F(a int) int {\n\tif a > 1 {\n\t\treturn a + 1\n"
       "\t}\n\treturn a\n}\n")
NEG = ("CONDITIONALS_NEGATION", "%s:4:7")
BND = ("CONDITIONALS_BOUNDARY", "%s:4:7")
ARI = ("ARITHMETIC_BASE", "%s:5:12")
BIG = 10 ** 13
STATUSES = ["KILLED", "LIVED", "NOT COVERED", "TIMED OUT", "NOT VIABLE",
            "SKIPPED"]


def git(root, *args):
    return subprocess.run(
        ["git", "-C", root, "-c", "user.name=qa", "-c", "user.email=qa@qa",
         "-c", "commit.gpgsign=false", *args],
        capture_output=True, text=True, check=True).stdout.strip()


def gremlins(lines, counts=None, extra=""):
    """One gremlins v0.6.0 output; `lines` is [(status, mutator, location)]."""
    c = {s: 0 for s in STATUSES}
    text = ""
    for status, mutator, location in lines:
        c[status] += 1
        text += "%13s %s at %s\n" % (status, mutator, location)
    c.update(counts or {})
    return text + extra + (
        "\nMutation testing completed in 2 seconds 1 millisecond\n"
        "Killed: %d, Lived: %d, Not covered: %d\n"
        "Timed out: %d, Not viable: %d, Skipped: %d\n"
        "Test efficacy: 50.00%%\nMutator coverage: 100.00%%\n" % (
            c["KILLED"], c["LIVED"], c["NOT COVERED"], c["TIMED OUT"],
            c["NOT VIABLE"], c["SKIPPED"]))


def m(status, mutant, file_="thing.go"):
    return (status, mutant[0], mutant[1] % file_)


def scoped_entry(pkg, file_, mutator, offset, code, nth=1, copies=1):
    return ("%s  %s  %s  offset=%d  nth=%d  copies=%d\n    code: %s\n"
            "    the branch assigns the value the variable already holds\n"
            % (pkg, file_, mutator, offset, nth, copies, code))


class Repo:
    """A temporary git repository with gated packages and an origin/main."""

    def __init__(self, pkgs=("internal/thing",)):
        self.root = os.path.realpath(tempfile.mkdtemp())
        git(self.root, "init", "-q", "-b", "work")
        self.write("go.mod", "module example.com/x\n\ngo 1.22\n")
        self.write("eq.txt", "# no adjudications\n")
        self.write(".gitignore", "stamp*.json\n")
        for p in pkgs:
            base = os.path.basename(p)
            self.write("%s/%s.go" % (p, base), SRC % base)
        self.commit("base")
        git(self.root, "update-ref", "refs/remotes/origin/main", "HEAD")
        self.eq = os.path.join(self.root, "eq.txt")
        self.stamp = os.path.join(self.root, "stamp.json")

    def path(self, rel):
        return os.path.join(self.root, rel)

    def write(self, rel, text):
        os.makedirs(os.path.dirname(self.path(rel)), exist_ok=True)
        with open(self.path(rel), "w") as f:
            f.write(text)

    def read(self, rel):
        with open(self.path(rel)) as f:
            return f.read()

    def edit(self, rel, old, new):
        text = self.read(rel)
        assert old in text, (rel, old)
        self.write(rel, text.replace(old, new))

    def commit(self, msg):
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "-m", msg)
        return git(self.root, "rev-parse", "HEAD")

    def head(self):
        return git(self.root, "rev-parse", "HEAD")

    def remove(self):
        shutil.rmtree(self.root, ignore_errors=True)


class Case(unittest.TestCase):
    PKGS = ("internal/thing",)

    def setUp(self):
        self.repo = Repo(self.PKGS)
        self.addCleanup(self.repo.remove)
        self.packages = ["./%s/" % p for p in self.PKGS]

    def scope(self, **kw):
        return cm.changed_lines(packages=self.packages, root=self.repo.root,
                                **kw)

    def judge(self, outputs, scope=None, **kw):
        """Run the gate with a fake runner; outputs is {pkg: text} or text."""
        out, err, calls = io.StringIO(), io.StringIO(), []

        def runner(pkg):
            calls.append(pkg)
            answer = outputs[pkg] if isinstance(outputs, dict) else outputs
            if isinstance(answer, BaseException):
                raise answer
            return answer() if callable(answer) else answer

        args = dict(packages=self.packages, runner=runner, out=out, err=err,
                    root=self.repo.root, free_bytes=BIG, cache_bytes=0,
                    scope=scope,
                    stamp_path=self.repo.stamp)
        args.update(kw)
        code = cm.run(self.repo.eq, **args)
        return code, out.getvalue(), err.getvalue(), calls

    WHOLE_CLEAN = [("KILLED", NEG), ("KILLED", BND), ("KILLED", ARI)]

    def whole_output(self, statuses=None, file_="thing.go"):
        return gremlins([m(s, mu, file_) for s, mu in
                         (statuses or self.WHOLE_CLEAN)])

    def change_line_5(self, rel="internal/thing/thing.go"):
        self.repo.edit(rel, "a + 1", "a + 2")

    def scoped_output(self, status_on_changed="KILLED"):
        return gremlins([m("SKIPPED", NEG), m("SKIPPED", BND),
                         m(status_on_changed, ARI)])


# --------------------------------------------------------------------------
# VTT-1377, VTT-1380, VTT-1381, D4, D5: changed_lines over a real repository
# --------------------------------------------------------------------------
class ChangedLines(Case):
    PKGS = ("internal/thing", "internal/thing/kid", "internal/other")

    def test_an_unchanged_tree_answers_the_base_and_no_lines(self):
        base, lines = self.scope()
        self.assertEqual(base, self.repo.head())
        self.assertEqual(lines, {})

    def test_an_uncommitted_change_is_answered_under_its_package(self):
        self.change_line_5()
        base, lines = self.scope()
        self.assertEqual(base, self.repo.head())
        self.assertEqual({p: {f: set(v) for f, v in fs.items()}
                          for p, fs in lines.items()},
                         {"internal/thing": {"thing.go": {5}}})

    def test_a_staged_change_is_counted(self):
        self.change_line_5()
        git(self.repo.root, "add", "-A")
        self.assertEqual(set(self.scope()[1]["internal/thing"]["thing.go"]),
                         {5})

    def test_a_committed_change_is_counted_against_the_merge_base(self):
        base = self.repo.head()
        self.change_line_5()
        self.repo.commit("branch work")
        got, lines = self.scope()
        self.assertEqual(got, base)
        self.assertEqual(set(lines["internal/thing"]["thing.go"]), {5})

    def test_committed_and_uncommitted_changes_are_both_counted(self):
        self.change_line_5()
        self.repo.commit("branch work")
        self.repo.edit("internal/thing/thing.go", "a > 1", "a > 3")
        _, lines = self.scope()
        self.assertEqual(set(lines["internal/thing"]["thing.go"]), {4, 5})

    def test_an_added_line_is_counted_and_moved_lines_are_not(self):
        self.repo.edit("internal/thing/thing.go", "\tif a > 1 {",
                       "\ta = a * 2\n\tif a > 1 {")
        _, lines = self.scope()
        self.assertEqual(set(lines["internal/thing"]["thing.go"]), {4})

    def test_a_test_file_is_left_out(self):
        self.repo.write("internal/thing/thing_test.go",
                        "package thing\n\nfunc g() int { return 1 + 1 }\n")
        git(self.repo.root, "add", "-A")
        self.assertEqual(self.scope()[1], {})

    def test_a_changed_tracked_test_file_is_left_out(self):
        self.repo.write("internal/thing/thing_test.go", "package thing\n")
        self.repo.commit("a test")
        git(self.repo.root, "update-ref", "refs/remotes/origin/main", "HEAD")
        self.repo.write("internal/thing/thing_test.go",
                        "package thing\n\nfunc g() int { return 1 + 1 }\n")
        self.assertEqual(self.scope()[1], {})

    def test_go_outside_every_gated_package_is_left_out(self):
        self.repo.write("cmd/tool/tool.go", SRC % "tool")
        self.repo.write("internal/thing/notes.txt", "a + 1\n")
        git(self.repo.root, "add", "-A")
        self.assertEqual(self.scope()[1], {})

    def test_a_gated_childs_line_belongs_to_the_child_alone(self):
        self.change_line_5("internal/thing/kid/kid.go")
        _, lines = self.scope()
        self.assertEqual(list(lines), ["internal/thing/kid"])
        self.assertEqual(set(lines["internal/thing/kid"]["kid.go"]), {5})

    def test_an_ungated_subdirectory_is_named_from_its_gated_parent(self):
        self.repo.write("internal/other/deep/deep.go", SRC % "deep")
        git(self.repo.root, "add", "-A")
        _, lines = self.scope()
        self.assertEqual(list(lines), ["internal/other"])
        self.assertEqual(list(lines["internal/other"]), ["deep/deep.go"])
        self.assertEqual(set(lines["internal/other"]["deep/deep.go"]),
                         set(range(1, 9)))

    def test_the_merge_base_is_used_not_the_tip_of_origin_main(self):
        fork = self.repo.head()
        # origin/main moves on after the fork, changing internal/other.
        git(self.repo.root, "checkout", "-q", "-b", "upstream")
        self.change_line_5("internal/other/other.go")
        tip = self.repo.commit("upstream work")
        git(self.repo.root, "update-ref", "refs/remotes/origin/main", tip)
        git(self.repo.root, "checkout", "-q", "work")
        self.change_line_5()
        base, lines = self.scope()
        self.assertEqual(base, fork)
        self.assertEqual(list(lines), ["internal/thing"])

    def test_a_local_main_ahead_of_origin_main_is_not_the_base(self):
        # D4: "a local `main` ahead of `origin/main` would move the merge
        # base past commits nobody mutated."
        origin = self.repo.head()
        self.change_line_5()
        self.repo.commit("unpushed")
        git(self.repo.root, "branch", "main", "HEAD")
        base, lines = self.scope()
        self.assertEqual(base, origin)
        self.assertEqual(set(lines["internal/thing"]["thing.go"]), {5})

    def test_the_default_base_is_origin_main(self):
        self.assertEqual(cm.BASE_REF, "origin/main")

    # VTT-1381
    def test_a_base_that_does_not_resolve_is_refused(self):
        with self.assertRaises(cm.EquivalentsError) as caught:
            self.scope(base="origin/absent")
        self.assertIn("git fetch origin main", str(caught.exception))

    def test_a_repository_with_no_origin_main_is_refused(self):
        git(self.repo.root, "update-ref", "-d", "refs/remotes/origin/main")
        self.change_line_5()
        with self.assertRaises(cm.EquivalentsError) as caught:
            self.scope()
        self.assertIn("git fetch origin main", str(caught.exception))

    def test_a_directory_git_does_not_know_is_refused(self):
        bare = os.path.realpath(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, bare, True)
        os.makedirs(bare + "/internal/thing")
        with self.assertRaises(cm.EquivalentsError):
            cm.changed_lines(packages=self.packages, root=bare)

    def test_a_base_sharing_no_history_is_refused(self):
        git(self.repo.root, "checkout", "-q", "--orphan", "island")
        self.repo.write("island.txt", "x\n")
        tip = self.repo.commit("island")
        git(self.repo.root, "update-ref", "refs/remotes/origin/main", tip)
        git(self.repo.root, "checkout", "-q", "work")
        with self.assertRaises(cm.EquivalentsError):
            self.scope()

    # VTT-1380 / D5 and the agreed departure
    def test_an_untracked_gated_go_file_is_refused_by_name(self):
        self.repo.write("internal/thing/fresh.go", SRC % "thing")
        with self.assertRaises(cm.EquivalentsError) as caught:
            self.scope()
        self.assertIn("internal/thing/fresh.go", str(caught.exception))
        self.assertIn("git add -N", str(caught.exception))

    def test_an_untracked_go_file_in_an_ungated_subdirectory_is_refused(self):
        self.repo.write("internal/other/deep/fresh.go", SRC % "deep")
        with self.assertRaises(cm.EquivalentsError) as caught:
            self.scope()
        self.assertIn("internal/other/deep/fresh.go", str(caught.exception))

    def test_every_untracked_gated_go_file_is_named(self):
        self.repo.write("internal/thing/fresh.go", SRC % "thing")
        self.repo.write("internal/other/newer.go", SRC % "other")
        with self.assertRaises(cm.EquivalentsError) as caught:
            self.scope()
        self.assertIn("internal/thing/fresh.go", str(caught.exception))
        self.assertIn("internal/other/newer.go", str(caught.exception))

    def test_an_untracked_test_file_is_not_refused(self):
        self.repo.write("internal/thing/fresh_test.go", "package thing\n")
        self.assertEqual(self.scope()[1], {})

    def test_an_untracked_go_file_outside_the_gate_is_not_refused(self):
        self.repo.write("cmd/tool/tool.go", SRC % "tool")
        self.repo.write("internal/thing/notes.txt", "x\n")
        self.assertEqual(self.scope()[1], {})

    def test_an_ignored_go_file_in_a_gated_package_is_not_refused(self):
        # Spec gap: D5 says "untracked"; an ignored file is read here as not
        # untracked in git's own sense (`git status` does not list it).
        self.repo.write(".gitignore", "stamp*.json\nscratch.go\n")
        self.repo.commit("ignore")
        git(self.repo.root, "update-ref", "refs/remotes/origin/main", "HEAD")
        self.repo.write("internal/thing/scratch.go", SRC % "thing")
        self.assertEqual(self.scope()[1], {})

    def test_git_add_n_turns_the_refusal_into_changed_lines(self):
        self.repo.write("internal/thing/fresh.go", SRC % "thing")
        git(self.repo.root, "add", "-N", "internal/thing/fresh.go")
        _, lines = self.scope()
        self.assertEqual(set(lines["internal/thing"]["fresh.go"]),
                         set(range(1, 9)))

    def test_a_users_diff_settings_do_not_change_the_answer(self):
        # D6 names `diff.external` in the developer's configuration.
        git(self.repo.root, "config", "diff.external", "/usr/bin/true")
        git(self.repo.root, "config", "diff.noprefix", "true")
        git(self.repo.root, "config", "diff.context", "7")
        git(self.repo.root, "config", "diff.mnemonicPrefix", "true")
        self.change_line_5()
        _, lines = self.scope()
        self.assertEqual(set(lines["internal/thing"]["thing.go"]), {5})

    def test_a_path_with_a_space_is_answered(self):
        self.repo.write("internal/other/a b.go", SRC % "other")
        git(self.repo.root, "add", "-A")
        _, lines = self.scope()
        self.assertIn("a b.go", lines["internal/other"])

    def test_owning_package_is_the_deepest_gated_directory(self):
        p = self.packages
        self.assertEqual(cm._norm_pkg(cm.owning_package(
            "internal/thing/kid/kid.go", p)), "internal/thing/kid")
        self.assertEqual(cm._norm_pkg(cm.owning_package(
            "internal/thing/thing.go", p)), "internal/thing")
        self.assertIsNone(cm.owning_package("cmd/tool/tool.go", p))
        self.assertIsNone(cm.owning_package("internal/thingy/x.go", p))


# --------------------------------------------------------------------------
# VTT-1377: the invocation
# --------------------------------------------------------------------------
class Invocation(unittest.TestCase):
    def test_a_scoped_run_names_the_base_and_no_path(self):
        args = cm.gremlins_args("./internal/sight/", base="abc123")
        self.assertIn("--diff", args)
        self.assertEqual(args[args.index("--diff") + 1], "abc123")
        self.assertNotIn("./internal/sight/", args)

    def test_a_whole_run_names_its_package_and_no_diff(self):
        args = cm.gremlins_args("./internal/sight/")
        self.assertIn("./internal/sight/", args)
        self.assertNotIn("--diff", args)

    def test_both_runs_leave_gated_children_out(self):
        for base in (None, "abc123"):
            args = cm.gremlins_args("./internal/rules/", base=base)
            self.assertIn("--exclude-files", args)
            self.assertEqual(args[args.index("--exclude-files") + 1],
                             "^conformance/")

    def test_a_scoped_run_starts_in_the_packages_directory(self):
        root = os.path.realpath(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, root, True)
        argv, where, env = cm.invocation(
            "./internal/sight/", "/cache", "/bin/gremlins", base="abc123",
            env={"GIT_EXTERNAL_DIFF": "/usr/bin/true"}, root=root)
        self.assertEqual(os.path.realpath(where),
                         os.path.join(root, "internal", "sight"))
        self.assertEqual(argv[0], "/bin/gremlins")
        self.assertIn("abc123", argv)
        self.assertEqual(env["GOCACHE"], "/cache")
        self.assertNotIn("GIT_EXTERNAL_DIFF", env)

    def test_a_whole_run_starts_at_the_root_with_no_diff(self):
        root = os.path.realpath(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, root, True)
        argv, where, env = cm.invocation(
            "./internal/sight/", "/cache", "/bin/gremlins", env={}, root=root)
        self.assertEqual(os.path.realpath(where), root)
        self.assertNotIn("--diff", argv)
        self.assertIn("./internal/sight/", argv)

    def test_the_scoped_git_settings_come_after_the_users(self):
        env = cm.scoped_git_env({
            "GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "diff.relative",
            "GIT_CONFIG_VALUE_0": "false", "GIT_EXTERNAL_DIFF": "x"})
        count = int(env["GIT_CONFIG_COUNT"])
        pairs = [(env["GIT_CONFIG_KEY_%d" % i], env["GIT_CONFIG_VALUE_%d" % i])
                 for i in range(count)]
        self.assertEqual(pairs[0], ("diff.relative", "false"))
        self.assertEqual(tuple(pairs[1:]), tuple(cm.SCOPED_GIT_SETTINGS))
        self.assertNotIn("GIT_EXTERNAL_DIFF", env)


# --------------------------------------------------------------------------
# The scoped run
# --------------------------------------------------------------------------
class ScopedRun(Case):
    PKGS = ("internal/thing", "internal/other")

    # VTT-1378, items 1 and 6
    def test_a_tree_equal_to_its_base_runs_nothing_names_the_base_passes(self):
        code, out, err, calls = self.judge(AssertionError("no run"),
                                           scope=self.scope())
        self.assertEqual(code, 0, err)
        self.assertEqual(calls, [])
        self.assertIn(self.repo.head()[:12], out)
        self.assertIn("nothing was mutated", out)

    def test_changed_tests_alone_run_nothing(self):
        self.repo.write("internal/thing/thing_test.go",
                        "package thing\n\nfunc g() int { return 1 + 1 }\n")
        git(self.repo.root, "add", "-A")
        code, out, _, calls = self.judge(AssertionError("no run"),
                                         scope=self.scope())
        self.assertEqual((code, calls), (0, []))
        self.assertIn("nothing was mutated", out)

    # VTT-1377
    def test_only_the_package_holding_a_changed_line_is_run(self):
        self.change_line_5()
        code, _, err, calls = self.judge(
            {"./internal/thing/": self.scoped_output()}, scope=self.scope())
        self.assertEqual(code, 0, err)
        self.assertEqual(calls, ["./internal/thing/"])

    def test_both_packages_run_when_both_changed(self):
        self.change_line_5()
        self.change_line_5("internal/other/other.go")
        other = gremlins([m("SKIPPED", NEG, "other.go"),
                          m("SKIPPED", BND, "other.go"),
                          m("KILLED", ARI, "other.go")])
        code, _, err, calls = self.judge(
            {"./internal/thing/": self.scoped_output(),
             "./internal/other/": other}, scope=self.scope())
        self.assertEqual(code, 0, err)
        self.assertEqual(sorted(calls),
                         ["./internal/other/", "./internal/thing/"])

    # item 3 and the table's "An unadjudicated survivor: fails"
    def test_an_unadjudicated_survivor_on_a_changed_line_fails(self):
        self.change_line_5()
        code, _, err, _ = self.judge(self.scoped_output("LIVED"),
                                     scope=self.scope())
        self.assertEqual(code, 1)
        self.assertIn("internal/thing  thing.go  ARITHMETIC_BASE  offset=10"
                      "  nth=1  copies=1", err)
        self.assertIn("    code: return a + 2", err)
        self.assertIn(cm.PLACEHOLDER, err)

    def test_an_adjudicated_survivor_on_a_changed_line_passes(self):
        self.change_line_5()
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "ARITHMETIC_BASE", 10, "return a + 2"))
        code, _, err, _ = self.judge(self.scoped_output("LIVED"),
                                     scope=self.scope())
        self.assertEqual(code, 0, err)

    def test_an_entry_for_another_mutator_excuses_nothing(self):
        self.repo.edit("internal/thing/thing.go", "a > 1", "a > 3")
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "CONDITIONALS_BOUNDARY", 6,
                                        "if a > 3 {"))
        output = gremlins([m("LIVED", NEG), m("KILLED", BND),
                           m("SKIPPED", ARI)])
        code, _, err, _ = self.judge(output, scope=self.scope())
        self.assertEqual(code, 1)
        self.assertIn("CONDITIONALS_NEGATION", err)

    # VTT-1376, item 4, D8
    def test_an_entry_on_unchanged_code_of_a_run_package_is_not_stale(self):
        self.change_line_5()
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "CONDITIONALS_BOUNDARY", 6,
                                        "if a > 1 {"))
        code, out, err, _ = self.judge(self.scoped_output(),
                                       scope=self.scope())
        self.assertEqual(code, 0, err)
        self.assertNotIn("no longer survives", out + err)

    def test_an_entry_on_a_changed_line_whose_mutant_died_is_not_stale(self):
        # Row VTT-1376: "the Go gate's run over a branch's changed lines
        # calls no adjudication stale"; D8: "whichever line it is on".
        self.change_line_5()
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "ARITHMETIC_BASE", 10, "return a + 2"))
        code, out, err, _ = self.judge(self.scoped_output("KILLED"),
                                       scope=self.scope())
        self.assertEqual(code, 0, err)
        self.assertNotIn("no longer survives", out + err)

    def test_an_entry_of_a_package_not_run_is_not_stale(self):
        self.change_line_5()
        self.repo.write("eq.txt", scoped_entry("internal/other", "other.go",
                                        "ARITHMETIC_BASE", 10, "return a + 1"))
        code, _, err, calls = self.judge(
            {"./internal/thing/": self.scoped_output()}, scope=self.scope())
        self.assertEqual(code, 0, err)
        self.assertEqual(calls, ["./internal/thing/"])

    def test_entries_are_not_stale_when_nothing_changed(self):
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "ARITHMETIC_BASE", 10, "return a + 1"))
        git(self.repo.root, "add", "-A")
        code, _, err, calls = self.judge(AssertionError("no run"),
                                         scope=self.scope())
        self.assertEqual((code, calls), (0, []), err)

    # The table: "The static check of every entry: runs over every entry"
    def test_the_static_check_refuses_an_entry_of_a_package_not_run(self):
        self.change_line_5()
        self.repo.write("eq.txt", scoped_entry("internal/other", "other.go",
                                        "ARITHMETIC_BASE", 10, "return a + 1",
                                        copies=2))
        code, _, err, calls = self.judge(
            {"./internal/thing/": self.scoped_output()}, scope=self.scope())
        self.assertEqual(code, 1)
        self.assertIn("copies=2", err)

    def test_the_static_check_fails_a_scoped_run_that_still_measures(self):
        # The plan's table: "The static check of every entry (VTT-302) runs
        # over every entry". The fault is reported and the run goes ahead.
        self.change_line_5()
        self.repo.write("eq.txt", scoped_entry("internal/other", "other.go",
                                        "ARITHMETIC_BASE", 10, "return a + 1",
                                        copies=2))
        code, _, err, calls = self.judge(
            {"./internal/thing/": self.scoped_output()}, scope=self.scope())
        self.assertEqual(code, 1)
        self.assertIn("EXCUSES NOTHING", err)
        self.assertEqual(calls, ["./internal/thing/"])

    def test_the_static_check_catches_a_second_copy_a_branch_adds(self):
        # D8: "it is what catches a branch that adds a second copy of an
        # adjudicated line".
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "ARITHMETIC_BASE", 10, "return a + 1"))
        self.repo.commit("adjudicated")
        git(self.repo.root, "update-ref", "refs/remotes/origin/main", "HEAD")
        self.repo.edit("internal/thing/thing.go", "\treturn a\n",
                       "\tif a < 0 {\n\t\treturn a + 1\n\t}\n\treturn a\n")
        output = gremlins([
            m("SKIPPED", NEG), m("SKIPPED", BND), m("SKIPPED", ARI),
            ("KILLED", "CONDITIONALS_NEGATION", "thing.go:7:7"),
            ("KILLED", "CONDITIONALS_BOUNDARY", "thing.go:7:7"),
            ("KILLED", "ARITHMETIC_BASE", "thing.go:8:12")])
        code, _, err, _ = self.judge(output, scope=self.scope())
        self.assertEqual(code, 1)
        self.assertIn("stands 2 time(s)", err)
        self.assertIn("copies=1", err)

    def test_the_static_check_runs_when_nothing_changed(self):
        # Spec gap: the table says the static check "runs over every entry";
        # VTT-1378 says an unchanged tree "passes". Resolved for the table.
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "ARITHMETIC_BASE", 10, "return a + 9"))
        code, _, err, calls = self.judge(AssertionError("no run"),
                                         scope=self.scope())
        self.assertEqual((code, calls), (1, []))
        self.assertIn("return a + 9", err)

    # VTT-1379, item 5, D6
    def test_a_mutant_run_on_a_line_not_computed_fails(self):
        self.change_line_5()
        output = gremlins([m("KILLED", NEG), m("SKIPPED", BND),
                           m("KILLED", ARI)])
        code, _, err, _ = self.judge(output, scope=self.scope())
        self.assertEqual(code, 1)
        self.assertIn("VTT-1379", err)

    def test_a_mutant_skipped_on_a_changed_line_fails(self):
        self.repo.edit("internal/thing/thing.go", "a > 1", "a > 3")
        self.change_line_5()
        output = gremlins([m("KILLED", NEG), m("KILLED", BND),
                           m("SKIPPED", ARI)])
        code, _, err, _ = self.judge(output, scope=self.scope())
        self.assertEqual(code, 1)
        self.assertIn("VTT-1379", err)

    def test_a_scope_that_matched_no_file_is_not_a_clean_run(self):
        self.change_line_5()
        output = gremlins([m("SKIPPED", NEG), m("SKIPPED", BND),
                           m("SKIPPED", ARI)])
        code, out, err, _ = self.judge(output, scope=self.scope())
        self.assertEqual(code, 1, out)
        self.assertIn("VTT-1379", err)

    def test_a_whole_program_run_under_a_scope_fails(self):
        # item 6: an empty diff inside gremlins mutates everything.
        self.change_line_5()
        code, _, err, _ = self.judge(self.whole_output(), scope=self.scope())
        self.assertEqual(code, 1)

    def test_a_survivor_off_scope_fails_even_when_adjudicated(self):
        # "an adjudication on a line the branch did not change ... excuses
        # nothing".
        self.change_line_5()
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "CONDITIONALS_BOUNDARY", 6,
                                        "if a > 1 {"))
        output = gremlins([m("SKIPPED", NEG), m("LIVED", BND),
                           m("KILLED", ARI)])
        code, _, err, _ = self.judge(output, scope=self.scope())
        self.assertEqual(code, 1)

    def test_changed_lines_holding_nothing_mutable_pass_all_skipped(self):
        # D6: "one whose changed lines hold nothing gremlins mutates passes
        # with every mutant skipped."
        self.repo.edit("internal/thing/thing.go", "\treturn a\n",
                       "\tprintln(a)\n\treturn a\n")
        output = gremlins([m("SKIPPED", NEG), m("SKIPPED", BND),
                           m("SKIPPED", ARI)])
        code, _, err, calls = self.judge(output, scope=self.scope())
        self.assertEqual(code, 0, err)
        self.assertEqual(calls, ["./internal/thing/"])

    def test_a_mutant_whose_position_cannot_be_read_fails(self):
        self.change_line_5()
        output = gremlins([m("SKIPPED", NEG), m("SKIPPED", BND),
                           m("KILLED", ARI),
                           ("KILLED", "ARITHMETIC_BASE", "thing.go")])
        code, _, err, _ = self.judge(output, scope=self.scope())
        self.assertEqual(code, 1)

    def test_a_mutant_in_a_file_the_scope_does_not_hold_fails_if_run(self):
        self.change_line_5()
        output = gremlins([m("SKIPPED", NEG), m("SKIPPED", BND),
                           m("KILLED", ARI),
                           ("KILLED", "ARITHMETIC_BASE", "elsewhere.go:5:12")])
        code, _, err, _ = self.judge(output, scope=self.scope())
        self.assertEqual(code, 1)

    def test_off_scope_names_what_ran_outside_and_was_skipped_inside(self):
        mutants = [("KILLED", "A", "thing.go:5:12"),
                   ("LIVED", "A", "thing.go:7:1"),
                   ("SKIPPED", "A", "thing.go:4:7"),
                   ("SKIPPED", "A", "thing.go:9:7"),
                   ("TIMED OUT", "A", "other.go:5:1")]
        ran, skipped = cm.off_scope(mutants, {"thing.go": {4, 5}})
        self.assertEqual(ran, [("LIVED", "A", "thing.go:7:1"),
                               ("TIMED OUT", "A", "other.go:5:1")])
        self.assertEqual(skipped, [("SKIPPED", "A", "thing.go:4:7")])

    def test_off_scope_counts_an_unreadable_position_as_both(self):
        # Docstring: "A position that cannot be read counts as both." Read
        # as: a mutant that ran there ran outside the scope, and one that
        # was skipped there was skipped inside it; neither goes unreported.
        ran_bad = ("KILLED", "A", "thing.go")
        skipped_bad = ("SKIPPED", "A", "thing.go:x:1")
        ran, skipped = cm.off_scope([ran_bad, skipped_bad], {"thing.go": {4}})
        self.assertEqual((ran, skipped), ([ran_bad], [skipped_bad]))

    def test_a_skipped_mutant_whose_position_cannot_be_read_fails(self):
        self.change_line_5()
        output = gremlins([m("SKIPPED", NEG), m("SKIPPED", BND),
                           m("KILLED", ARI),
                           ("SKIPPED", "ARITHMETIC_BASE", "thing.go")])
        code, _, err, _ = self.judge(output, scope=self.scope())
        self.assertEqual(code, 1)

    def test_off_scope_answers_nothing_for_a_run_held_to_its_lines(self):
        mutants = [("KILLED", "A", "thing.go:5:12"),
                   ("SKIPPED", "A", "thing.go:4:7")]
        self.assertEqual(cm.off_scope(mutants, {"thing.go": {5}}), ([], []))

    # The table's rows shared by both runs
    def test_a_survivor_whose_line_cannot_be_read_fails(self):
        self.change_line_5()
        output = gremlins([m("SKIPPED", NEG), m("SKIPPED", BND),
                           ("LIVED", "ARITHMETIC_BASE", "thing.go:5:300")])
        code, _, err, _ = self.judge(output, scope=self.scope())
        self.assertEqual(code, 1)

    def test_a_run_gremlins_could_not_restore_fails(self):
        self.change_line_5()
        output = gremlins(
            [m("SKIPPED", NEG), m("SKIPPED", BND), m("KILLED", ARI)],
            extra="ERROR: failed to restore mutation at thing.go:5:12\n"
                  "\tno space left on device\n")
        code, _, err, _ = self.judge(output, scope=self.scope())
        self.assertNotEqual(code, 0)

    def test_a_summary_that_does_not_add_up_fails(self):
        self.change_line_5()
        output = gremlins(
            [m("SKIPPED", NEG), m("SKIPPED", BND), m("KILLED", ARI)],
            counts={"KILLED": 2})
        code, _, err, _ = self.judge(output, scope=self.scope())
        self.assertNotEqual(code, 0)

    def test_a_run_with_no_summary_fails(self):
        self.change_line_5()
        code, _, err, _ = self.judge("", scope=self.scope())
        self.assertNotEqual(code, 0)

    def test_the_timeout_cap_counts_the_mutants_run_not_the_skipped(self):
        # Table: "as today, over the mutants run (open point 1)".
        self.repo.edit("internal/thing/thing.go", "a > 1", "a > 3")
        output = gremlins([m("TIMED OUT", NEG), m("TIMED OUT", BND),
                           m("SKIPPED", ARI), m("SKIPPED", ARI),
                           m("SKIPPED", ARI), m("SKIPPED", ARI)])
        code, _, err, _ = self.judge(output, scope=self.scope())
        self.assertNotEqual(code, 0)

    def test_one_timeout_among_killed_mutants_passes(self):
        self.repo.edit("internal/thing/thing.go", "a > 1", "a > 3")
        self.change_line_5()
        output = gremlins([m("TIMED OUT", NEG), m("KILLED", BND),
                           m("KILLED", ARI)])
        code, _, err, _ = self.judge(output, scope=self.scope())
        self.assertEqual(code, 0, err)

    def test_the_disk_floor_refuses_before_any_run(self):
        self.change_line_5()
        code, _, err, calls = self.judge(
            self.scoped_output(), scope=self.scope(),
            free_bytes=cm.MIN_FREE_BYTES - 1)
        self.assertEqual((code, calls), (1, []))

    def test_the_disk_floor_admits_its_own_figure(self):
        self.change_line_5()
        code, _, err, calls = self.judge(
            self.scoped_output(), scope=self.scope(),
            free_bytes=cm.MIN_FREE_BYTES)
        self.assertEqual(code, 0, err)

    def test_an_unresolvable_package_is_refused(self):
        self.repo.edit("internal/other/other.go", "package other",
                       "package main")
        self.change_line_5()
        code, _, err, calls = self.judge(
            {"./internal/thing/": self.scoped_output(),
             "./internal/other/": gremlins([])}, scope=self.scope())
        self.assertEqual(code, 1)
        self.assertIn("internal/other", err)

    def test_a_dropped_symlink_is_refused(self):
        os.symlink("thing.go", self.repo.path("internal/thing/link.txt"))
        self.change_line_5()
        code, _, err, _ = self.judge(self.scoped_output(), scope=self.scope())
        self.assertEqual(code, 1)
        self.assertIn("link.txt", err)

    def test_no_verdict_is_reused(self):
        self.change_line_5()
        scope = self.scope()
        first = self.judge(self.scoped_output(), scope=scope)
        second = self.judge(self.scoped_output(), scope=scope)
        self.assertEqual(first[3], ["./internal/thing/"])
        self.assertEqual(second[3], ["./internal/thing/"])

    # VTT-1384, item 8, D15
    def test_the_step_says_there_has_been_no_whole_run_and_passes(self):
        code, out, err, _ = self.judge(AssertionError("no run"),
                                       scope=self.scope())
        self.assertEqual(code, 0, err)
        self.assertIn("no whole run has been made in this work tree", out)

    def test_the_step_names_the_commit_the_last_whole_run_measured(self):
        cm.write_stamp(self.repo.stamp, "0123456789abcdef0123", True, True)
        self.change_line_5()
        code, out, err, _ = self.judge(self.scoped_output(),
                                       scope=self.scope())
        self.assertEqual(code, 0, err)
        self.assertIn("0123456789ab", out)
        self.assertIn("in this work tree", out)

    def test_a_failed_whole_run_does_not_fail_the_step(self):
        cm.write_stamp(self.repo.stamp, "0123456789abcdef0123", False, False)
        self.change_line_5()
        code, out, err, _ = self.judge(self.scoped_output(),
                                       scope=self.scope())
        self.assertEqual(code, 0, err)
        self.assertIn("and failed", out)
        self.assertIn("uncommitted changes", out)

    def test_an_unreadable_stamp_does_not_fail_the_step(self):
        with open(self.repo.stamp, "w") as f:
            f.write("{not json")
        self.change_line_5()
        code, out, err, _ = self.judge(self.scoped_output(),
                                       scope=self.scope())
        self.assertEqual(code, 0, err)
        self.assertIn("cannot be read", out + err)

    def test_a_passed_whole_run_does_not_pass_a_failing_step(self):
        cm.write_stamp(self.repo.stamp, "0123456789abcdef0123", True, True)
        self.change_line_5()
        code, out, err, _ = self.judge(self.scoped_output("LIVED"),
                                       scope=self.scope())
        self.assertEqual(code, 1)

    def test_a_failing_step_still_names_the_last_whole_run(self):
        # Spec gap: row VTT-1384 says the run "names the commit ... or says
        # there has been none" with no exception for a failing verdict.
        cm.write_stamp(self.repo.stamp, "0123456789abcdef0123", True, True)
        self.change_line_5()
        _, out, err, _ = self.judge(self.scoped_output("LIVED"),
                                    scope=self.scope())
        self.assertIn("0123456789ab", out + err)

    def test_the_step_writes_no_stamp(self):
        self.change_line_5()
        self.judge(self.scoped_output(), scope=self.scope())
        self.assertFalse(os.path.exists(self.repo.stamp))

    def test_the_step_leaves_an_existing_stamp_as_it_was(self):
        cm.write_stamp(self.repo.stamp, "0123456789abcdef0123", True, True)
        with open(self.repo.stamp, "rb") as f:
            before = f.read()
        self.change_line_5()
        self.judge(self.scoped_output("LIVED"), scope=self.scope())
        with open(self.repo.stamp, "rb") as f:
            self.assertEqual(f.read(), before)


# --------------------------------------------------------------------------
# The whole run
# --------------------------------------------------------------------------
class WholeRun(Case):
    PKGS = ("internal/thing", "internal/other")

    def outputs(self, thing=None, other=None):
        return {"./internal/thing/": thing or self.whole_output(),
                "./internal/other/": other or
                self.whole_output(file_="other.go")}

    def test_every_package_is_run_and_a_clean_run_passes(self):
        code, _, err, calls = self.judge(self.outputs())
        self.assertEqual(code, 0, err)
        self.assertEqual(sorted(calls),
                         ["./internal/other/", "./internal/thing/"])

    def test_every_package_is_run_whatever_the_branch_changed(self):
        self.change_line_5()
        code, _, err, calls = self.judge(self.outputs())
        self.assertEqual(code, 0, err)
        self.assertEqual(len(calls), 2)

    def test_an_unadjudicated_survivor_fails(self):
        thing = self.whole_output([("LIVED", NEG), ("KILLED", BND),
                                   ("KILLED", ARI)])
        code, _, err, _ = self.judge(self.outputs(thing))
        self.assertEqual(code, 1)
        self.assertIn("internal/thing  thing.go  CONDITIONALS_NEGATION"
                      "  offset=6  nth=1  copies=1", err)

    def test_an_adjudicated_survivor_passes(self):
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "CONDITIONALS_NEGATION", 6,
                                        "if a > 1 {"))
        thing = self.whole_output([("LIVED", NEG), ("KILLED", BND),
                                   ("KILLED", ARI)])
        code, _, err, _ = self.judge(self.outputs(thing))
        self.assertEqual(code, 0, err)

    # VTT-1376
    def test_an_entry_that_claims_no_mutant_fails(self):
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "CONDITIONALS_NEGATION", 6,
                                        "if a > 1 {"))
        code, _, err, _ = self.judge(self.outputs())
        self.assertEqual(code, 1)
        self.assertIn("no longer survives", err)
        self.assertIn("CONDITIONALS_NEGATION", err)

    def test_an_entry_that_claims_a_timed_out_mutant_is_not_stale(self):
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "CONDITIONALS_NEGATION", 6,
                                        "if a > 1 {"))
        thing = self.whole_output([("TIMED OUT", NEG), ("KILLED", BND),
                                   ("KILLED", ARI)])
        code, _, err, _ = self.judge(self.outputs(thing))
        self.assertEqual(code, 0, err)

    def test_a_timed_out_mutant_with_no_entry_does_not_fail(self):
        thing = self.whole_output([("TIMED OUT", NEG), ("KILLED", BND),
                                   ("KILLED", ARI)])
        code, _, err, _ = self.judge(self.outputs(thing))
        self.assertEqual(code, 0, err)

    def test_a_stale_entry_is_stale_on_a_branch_that_changed_its_line(self):
        self.change_line_5()
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "ARITHMETIC_BASE", 10, "return a + 2"))
        code, _, err, _ = self.judge(self.outputs())
        self.assertEqual(code, 1)
        self.assertIn("no longer survives", err)

    def test_one_entry_claims_one_survivor(self):
        # SPEC-020 / VTT-300: two copies of the code, one entry, two
        # survivors under distinct keys.
        self.repo.edit("internal/thing/thing.go", "\treturn a\n",
                       "\tif a < 0 {\n\t\treturn a + 1\n\t}\n\treturn a\n")
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "ARITHMETIC_BASE", 10, "return a + 1",
                                        nth=1, copies=2))
        thing = gremlins([m("KILLED", NEG), m("KILLED", BND), m("LIVED", ARI),
                          ("LIVED", "ARITHMETIC_BASE", "thing.go:8:12"),
                          ("KILLED", "CONDITIONALS_BOUNDARY", "thing.go:7:7"),
                          ("KILLED", "CONDITIONALS_NEGATION", "thing.go:7:7")])
        code, _, err, _ = self.judge(self.outputs(thing))
        self.assertEqual(code, 1)
        self.assertIn("nth=2  copies=2", err)

    # VTT-1383, D13
    def test_a_whole_run_in_which_a_mutant_was_skipped_fails(self):
        thing = self.whole_output([("SKIPPED", NEG), ("KILLED", BND),
                                   ("KILLED", ARI)])
        code, _, err, _ = self.judge(self.outputs(thing))
        self.assertEqual(code, 1)
        self.assertIn("VTT-1383", err)
        self.assertIn("skipped", err)

    def test_a_whole_run_skipped_everywhere_fails(self):
        thing = self.whole_output([("SKIPPED", NEG), ("SKIPPED", BND),
                                   ("SKIPPED", ARI)])
        code, _, err, _ = self.judge(self.outputs(thing))
        self.assertEqual(code, 1)

    def test_a_skip_counted_in_the_summary_alone_fails(self):
        # Either as a skipped mutant or as a summary that does not add up.
        thing = gremlins([m("KILLED", NEG), m("KILLED", BND),
                          m("KILLED", ARI)], counts={"SKIPPED": 1})
        code, _, err, _ = self.judge(self.outputs(thing))
        self.assertEqual(code, 1)

    # The table's shared rows
    def test_a_survivor_whose_line_cannot_be_read_fails(self):
        thing = gremlins([m("KILLED", NEG), m("KILLED", BND),
                          ("LIVED", "ARITHMETIC_BASE", "thing.go:99:12")])
        code, _, err, _ = self.judge(self.outputs(thing))
        self.assertEqual(code, 1)
        self.assertIn("VTT-304", err)

    def test_a_run_gremlins_could_not_apply_fails(self):
        thing = gremlins(
            [m("KILLED", NEG), m("KILLED", BND), m("KILLED", ARI)],
            extra="ERROR: failed to apply mutation at thing.go:5:12\n"
                  "\tno space left on device\n")
        code, _, err, _ = self.judge(self.outputs(thing))
        self.assertNotEqual(code, 0)

    def test_a_summary_that_does_not_add_up_fails(self):
        thing = gremlins([m("KILLED", NEG), m("KILLED", BND),
                          m("KILLED", ARI)], counts={"KILLED": 7})
        code, _, err, _ = self.judge(self.outputs(thing))
        self.assertNotEqual(code, 0)

    def test_a_majority_of_timeouts_fails(self):
        thing = self.whole_output([("TIMED OUT", NEG), ("TIMED OUT", BND),
                                   ("KILLED", ARI)])
        code, _, err, _ = self.judge(self.outputs(thing))
        self.assertNotEqual(code, 0)

    def test_the_static_check_refuses_before_any_run(self):
        self.repo.write("eq.txt", scoped_entry("internal/other", "other.go",
                                        "ARITHMETIC_BASE", 10, "return a + 1",
                                        nth=2, copies=1))
        code, _, err, calls = self.judge(self.outputs())
        self.assertEqual(code, 1)
        self.assertIn("nth=2", err)

    def test_the_static_check_fails_a_whole_run_that_still_measures(self):
        self.repo.write("eq.txt", scoped_entry("internal/other", "other.go",
                                        "ARITHMETIC_BASE", 10, "return a + 1",
                                        nth=2, copies=1))
        code, _, err, calls = self.judge(self.outputs())
        self.assertEqual(code, 1)
        self.assertIn("EXCUSES NOTHING", err)
        self.assertEqual(len(calls), 2)

    def test_an_entry_the_tree_refutes_excuses_no_survivor(self):
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "ARITHMETIC_BASE", 10, "return a + 1",
                                        copies=3))
        thing = self.whole_output([("KILLED", NEG), ("KILLED", BND),
                                   ("LIVED", ARI)])
        code, out, err, _ = self.judge(self.outputs(thing))
        self.assertEqual(code, 1)

    def test_an_entry_without_a_reason_is_refused(self):
        self.repo.write("eq.txt", "internal/thing  thing.go  "
                        "ARITHMETIC_BASE  offset=10  nth=1  copies=1\n"
                        "    code: return a + 1\n")
        code, _, err, calls = self.judge(self.outputs())
        self.assertNotEqual(code, 0)
        self.assertEqual(calls, [])

    def test_the_disk_floor_refuses_before_any_run(self):
        code, _, err, calls = self.judge(self.outputs(), free_bytes=1024)
        self.assertEqual((code, calls), (1, []))
        self.assertIn("24 GiB", err)

    def test_an_unresolvable_package_is_refused(self):
        self.repo.edit("internal/other/other.go", "package other",
                       "package main")
        code, _, err, calls = self.judge(self.outputs())
        self.assertEqual(code, 1)
        self.assertIn("internal/other", err)

    def test_a_dropped_symlink_is_refused(self):
        os.symlink("thing.go", self.repo.path("internal/thing/link.txt"))
        code, _, err, _ = self.judge(self.outputs())
        self.assertEqual(code, 1)
        self.assertIn("link.txt", err)

    def test_no_verdict_is_reused(self):
        first = self.judge(self.outputs())
        second = self.judge(self.outputs())
        self.assertEqual(len(first[3]), 2)
        self.assertEqual(len(second[3]), 2)

    def test_the_whole_run_does_not_print_the_last_whole_runs_line(self):
        # Spec gap: D15 gives the line to "the scoped step" only.
        cm.write_stamp(self.repo.stamp, "0123456789abcdef0123", True, True)
        _, out, err, _ = self.judge(self.outputs())
        self.assertNotIn("0123456789ab", out + err)


# --------------------------------------------------------------------------
# VTT-1385, D15: the stamp
# --------------------------------------------------------------------------
class Stamp(Case):
    PKGS = ("internal/thing", "internal/other")

    def outputs(self, thing=None, other=None):
        return {"./internal/thing/": thing or self.whole_output(),
                "./internal/other/": other or
                self.whole_output(file_="other.go")}

    def stamp(self):
        with open(self.repo.stamp) as f:
            return json.load(f)

    def test_a_whole_run_that_passed_writes_what_it_measured(self):
        code, _, err, _ = self.judge(self.outputs())
        self.assertEqual(code, 0, err)
        self.assertEqual(self.stamp(), {"commit": self.repo.head(),
                                        "clean": True, "passed": True})
        line = cm.last_whole_run(self.repo.stamp)
        self.assertIn(self.repo.head()[:12], line)
        self.assertNotIn("failed", line)
        self.assertNotIn("uncommitted", line)

    def test_a_whole_run_on_a_changed_tree_says_so(self):
        self.change_line_5()
        self.judge(self.outputs())
        self.assertIs(self.stamp()["clean"], False)
        self.assertIn("on a tree with uncommitted changes",
                      cm.last_whole_run(self.repo.stamp))

    def test_an_untracked_file_makes_the_tree_not_clean(self):
        # D15: "whether `git status` was clean then".
        self.repo.write("notes.txt", "x\n")
        self.assertEqual(cm.tree_state(self.repo.root),
                         (self.repo.head(), False))

    def test_tree_state_of_a_clean_tree(self):
        self.assertEqual(cm.tree_state(self.repo.root),
                         (self.repo.head(), True))

    def test_tree_state_where_git_cannot_say(self):
        bare = os.path.realpath(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, bare, True)
        self.assertIsNone(cm.tree_state(bare))

    def test_a_whole_run_that_measured_everything_and_failed_says_so(self):
        thing = self.whole_output([("LIVED", NEG), ("KILLED", BND),
                                   ("KILLED", ARI)])
        code, _, _, _ = self.judge(self.outputs(thing))
        self.assertEqual(code, 1)
        self.assertEqual(self.stamp(), {"commit": self.repo.head(),
                                        "clean": True, "passed": False})
        self.assertIn("and failed", cm.last_whole_run(self.repo.stamp))

    def test_a_whole_run_failed_by_a_stale_entry_alone_says_failed(self):
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "CONDITIONALS_NEGATION", 6,
                                        "if a > 1 {"))
        self.repo.commit("entry")
        code, _, _, _ = self.judge(self.outputs())
        self.assertEqual(code, 1)
        self.assertIs(self.stamp()["passed"], False)

    def test_the_stamp_holds_the_state_when_the_run_began(self):
        # D15: "the commit checked out when it began, whether `git status`
        # was clean then".
        began = self.repo.head()

        def dirty_then_answer():
            self.repo.write("notes.txt", "written while the run was going\n")
            return self.whole_output()

        outputs = self.outputs()
        outputs["./internal/thing/"] = dirty_then_answer
        code, _, err, _ = self.judge(outputs)
        self.assertEqual(code, 0, err)
        self.assertEqual(self.stamp(), {"commit": began, "clean": True,
                                        "passed": True})

    def test_state_of_is_asked_for_the_roots_state(self):
        seen = []

        def state_of(root):
            seen.append(root)
            return ("feedfacefeedfacefeed", False)

        self.judge(self.outputs(), state_of=state_of)
        self.assertEqual(seen[:1], [self.repo.root])
        self.assertEqual(self.stamp()["commit"], "feedfacefeedfacefeed")
        self.assertIs(self.stamp()["clean"], False)

    def refused(self, outputs=None, **kw):
        code, _, err, _ = self.judge(outputs or self.outputs(), **kw)
        self.assertNotEqual(code, 0)
        self.assertFalse(os.path.exists(self.repo.stamp), err)

    def test_a_run_refused_by_the_disk_floor_writes_none(self):
        self.refused(free_bytes=1024)

    def test_a_run_failed_by_the_static_check_never_stamps_a_pass(self):
        self.repo.write("eq.txt", scoped_entry("internal/thing", "thing.go",
                                        "ARITHMETIC_BASE", 10, "return a + 1",
                                        copies=3))
        code, _, _, _ = self.judge(self.outputs())
        self.assertEqual(code, 1)
        self.assertIs(self.stamp()["passed"], False)

    def test_a_run_refused_for_an_unresolvable_package_writes_none(self):
        self.repo.edit("internal/other/other.go", "package other",
                       "package main")
        self.refused()

    def test_a_run_refused_for_a_symlink_writes_none(self):
        os.symlink("thing.go", self.repo.path("internal/thing/link.txt"))
        self.refused()

    def test_a_run_with_a_skipped_mutant_writes_none(self):
        skipped = gremlins([m("SKIPPED", NEG, "other.go"),
                            m("KILLED", BND, "other.go"),
                            m("KILLED", ARI, "other.go")])
        self.refused(self.outputs(other=skipped))

    def test_a_run_gremlins_did_not_complete_writes_none(self):
        self.refused(self.outputs(other="panic: something\n"))

    def test_a_run_whose_summary_does_not_add_up_writes_none(self):
        bad = gremlins([m("KILLED", NEG, "other.go")], counts={"KILLED": 3})
        self.refused(self.outputs(other=bad))

    def test_a_run_gremlins_could_not_restore_writes_none(self):
        bad = gremlins([m("KILLED", NEG, "other.go"),
                        m("KILLED", BND, "other.go"),
                        m("KILLED", ARI, "other.go")],
                       extra="ERROR: failed to restore mutation at x\n")
        self.refused(self.outputs(other=bad))

    def test_a_run_with_a_majority_of_timeouts_writes_none(self):
        bad = gremlins([m("TIMED OUT", NEG, "other.go"),
                        m("TIMED OUT", BND, "other.go"),
                        m("KILLED", ARI, "other.go")])
        self.refused(self.outputs(other=bad))

    def test_a_refused_run_leaves_the_earlier_stamp_as_it_was(self):
        cm.write_stamp(self.repo.stamp, "0123456789abcdef0123", True, True)
        with open(self.repo.stamp, "rb") as f:
            before = f.read()
        code, _, _, _ = self.judge(self.outputs(), free_bytes=1024)
        self.assertEqual(code, 1)
        with open(self.repo.stamp, "rb") as f:
            self.assertEqual(f.read(), before)

    def test_a_later_complete_run_replaces_the_stamp(self):
        cm.write_stamp(self.repo.stamp, "0123456789abcdef0123", False, False)
        self.judge(self.outputs())
        self.assertEqual(self.stamp()["commit"], self.repo.head())

    def test_write_stamp_leaves_no_temporary_file(self):
        where = os.path.join(self.repo.root, "made", "by", "the", "run")
        path = os.path.join(where, "stamp.json")
        cm.write_stamp(path, "0123456789abcdef0123", True, False)
        self.assertEqual(os.listdir(where), ["stamp.json"])
        with open(path) as f:
            self.assertEqual(json.load(f), {"commit": "0123456789abcdef0123",
                                            "clean": True, "passed": False})

    def test_a_stamp_lacking_clean_and_passed_cannot_be_read(self):
        with open(self.repo.stamp, "w") as f:
            json.dump({"commit": "0123456789abcdef0123"}, f)
        self.assertIn("cannot be read", cm.last_whole_run(self.repo.stamp))

    def test_a_stamp_silent_on_clean_or_passed_never_reads_as_a_clean_pass(
            self):
        for text in ('{"commit": "0123456789abcdef0123"}',
                     '{"commit": "0123456789abcdef0123", "clean": true}',
                     '{"commit": "0123456789abcdef0123", "passed": true}'):
            with open(self.repo.stamp, "w") as f:
                f.write(text)
            line = cm.last_whole_run(self.repo.stamp)
            self.assertTrue("cannot be read" in line or "failed" in line
                            or "uncommitted" in line, line)

    def test_a_stamp_with_null_fields_is_read_as_not(self):
        with open(self.repo.stamp, "w") as f:
            json.dump({"commit": "0123456789abcdef0123", "clean": None,
                       "passed": None}, f)
        line = cm.last_whole_run(self.repo.stamp)
        self.assertIn("uncommitted changes", line)
        self.assertIn("failed", line)

    def test_a_stamp_with_non_boolean_fields_is_read_as_not(self):
        with open(self.repo.stamp, "w") as f:
            json.dump({"commit": "0123456789abcdef0123", "clean": "yes",
                       "passed": 1}, f)
        line = cm.last_whole_run(self.repo.stamp)
        self.assertIn("uncommitted changes", line)
        self.assertIn("failed", line)

    def test_a_stamp_with_no_commit_cannot_be_read(self):
        for text in ("", "garbage", "[1]", '{"clean": true, "passed": true}',
                     '{"commit": 7, "clean": true, "passed": true}',
                     '{"commit": "", "clean": true, "passed": true}'):
            with open(self.repo.stamp, "w") as f:
                f.write(text)
            self.assertIn("cannot be read",
                          cm.last_whole_run(self.repo.stamp), text)

    def test_no_stamp_says_no_whole_run(self):
        line = cm.last_whole_run(self.repo.stamp)
        self.assertIn("no whole run has been made in this work tree", line)
        self.assertIn("check:mutation:full", line)

    def test_the_stamp_lives_under_the_ignored_reports(self):
        self.assertEqual(cm.STAMP_PATH,
                         os.path.join("reports", "mutation-whole-run.json"))
        ignored = subprocess.run(
            ["git", "-C", REPO, "check-ignore", "-q", cm.STAMP_PATH])
        self.assertEqual(ignored.returncode, 0)


# --------------------------------------------------------------------------
# VTT-1386, D14: the command line. `run` and `changed_lines` are replaced by
# recorders so that no mutation run can start.
# --------------------------------------------------------------------------
class CommandLine(unittest.TestCase):
    def setUp(self):
        self.repo = Repo(("internal/sight",))
        self.addCleanup(self.repo.remove)
        self.calls = []
        self.answer = 0
        real_run, real_cwd = cm.run, os.getcwd()

        def recorder(*args, **kw):
            self.calls.append((args, kw))
            return self.answer

        cm.run = recorder
        os.chdir(self.repo.root)

        def restore():
            cm.run = real_run
            os.chdir(real_cwd)

        self.addCleanup(restore)

    def main(self, *argv):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            try:
                code = cm.main(["check-mutation.py", *argv])
            except SystemExit as stop:
                code = stop.code
        return code, out.getvalue() + err.getvalue()

    def scope_of(self, call):
        args, kw = call
        return kw.get("scope")

    def test_a_command_line_that_names_no_run_is_refused(self):
        for argv in ([], ["eq.txt"], ["eq.txt", "eq.txt"], ["full", "eq.txt"],
                     ["changed"], ["whole"], ["Whole", "eq.txt"],
                     ["eq.txt", "whole"], ["--whole", "eq.txt"],
                     ["changed", "whole", "eq.txt"],
                     ["whole", "eq.txt", "extra"]):
            code, text = self.main(*argv)
            self.assertNotIn(code, (0, None), argv)
            self.assertEqual(self.calls, [], argv)
            self.assertIn("changed <equivalents-file>", text)
            self.assertIn("whole <equivalents-file>", text)

    def test_whole_starts_the_whole_run(self):
        code, _ = self.main("whole", "eq.txt")
        self.assertEqual(code, 0)
        self.assertEqual(len(self.calls), 1)
        args, kw = self.calls[0]
        self.assertIsNone(self.scope_of(self.calls[0]))
        self.assertIn("eq.txt", list(args) + list(kw.values()))
        self.assertTrue(kw.get("stamp_path"), "the whole run writes a stamp")

    def test_changed_starts_the_run_over_changed_lines(self):
        self.repo.edit("internal/sight/sight.go", "a + 1", "a + 2")
        code, _ = self.main("changed", "eq.txt")
        self.assertEqual(code, 0)
        self.assertEqual(len(self.calls), 1)
        base, lines = self.scope_of(self.calls[0])
        self.assertEqual(base, self.repo.head())
        self.assertEqual(set(lines["internal/sight"]["sight.go"]), {5})
        self.assertTrue(self.calls[0][1].get("stamp_path"),
                        "the step reads the stamp")

    def test_the_two_runs_share_one_stamp(self):
        self.main("whole", "eq.txt")
        self.main("changed", "eq.txt")
        self.assertEqual(self.calls[0][1]["stamp_path"],
                         self.calls[1][1]["stamp_path"])

    def test_the_runs_verdict_is_the_exit_code(self):
        self.answer = 1
        self.assertEqual(self.main("whole", "eq.txt")[0], 1)
        self.assertEqual(self.main("changed", "eq.txt")[0], 1)

    # VTT-1380: "before any mutant runs, by a line naming the file"
    def test_changed_refuses_an_untracked_gated_go_file_before_any_run(self):
        self.repo.write("internal/sight/fresh.go", SRC % "sight")
        code, text = self.main("changed", "eq.txt")
        self.assertNotIn(code, (0, None))
        self.assertEqual(self.calls, [])
        self.assertIn("internal/sight/fresh.go", text)

    def test_whole_does_not_refuse_an_untracked_gated_go_file(self):
        # Row VTT-1380 binds "the run over changed lines" alone.
        self.repo.write("internal/sight/fresh.go", SRC % "sight")
        code, _ = self.main("whole", "eq.txt")
        self.assertEqual(code, 0)
        self.assertEqual(len(self.calls), 1)

    # VTT-1381
    def test_changed_refuses_a_base_that_does_not_resolve(self):
        git(self.repo.root, "update-ref", "-d", "refs/remotes/origin/main")
        code, text = self.main("changed", "eq.txt")
        self.assertNotIn(code, (0, None))
        self.assertEqual(self.calls, [])
        self.assertIn("git fetch origin main", text)

    def test_whole_needs_no_base(self):
        git(self.repo.root, "update-ref", "-d", "refs/remotes/origin/main")
        code, _ = self.main("whole", "eq.txt")
        self.assertEqual(code, 0)
        self.assertEqual(len(self.calls), 1)


# --------------------------------------------------------------------------
# VTT-1382, item 7: the Taskfile, read through `task --dry` alone
# --------------------------------------------------------------------------
class Tasks(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        def dry(name):
            done = subprocess.run(["task", "--dry", name], cwd=REPO,
                                  capture_output=True, text=True)
            return done.returncode, done.stdout + done.stderr
        cls.check = dry("check")
        cls.full = dry("check:mutation:full")

    def invocations(self, text):
        return [line.strip() for line in text.splitlines()
                if "check-mutation.py" in line
                and not line.strip().startswith("#")]

    def test_task_check_starts_no_whole_run(self):
        code, text = self.check
        self.assertEqual(code, 0, text)
        self.assertNotIn("check:mutation:full", text)
        for line in self.invocations(text):
            self.assertNotIn(" whole", line)

    def test_task_check_starts_the_run_over_changed_lines(self):
        _, text = self.check
        self.assertEqual(self.invocations(text), [
            "python3 tools/check-mutation.py changed "
            "tools/mutation-equivalents.txt"])

    def test_the_whole_run_is_one_named_task(self):
        code, text = self.full
        self.assertEqual(code, 0, text)
        self.assertEqual(self.invocations(text), [
            "python3 tools/check-mutation.py whole "
            "tools/mutation-equivalents.txt"])

    def test_no_other_task_check_step_reaches_gremlins(self):
        _, text = self.check
        self.assertNotIn("gremlins unleash", text)
        self.assertNotIn("audit:mutation", text)



DISK_GOOD = """       KILLED CONDITIONALS_BOUNDARY at a.go:10:5

Mutation testing completed in 1 second
Killed: 1, Lived: 0, Not covered: 0
Timed out: 0, Not viable: 0, Skipped: 0
Test efficacy: 100.00%
Mutator coverage: 100.00%
"""
DISK_H = "c0ffee" + "5" * 34
DISK_WORDS = re.compile(r"GiB|\bfree\b|floor|disk|space|go clean", re.I)
DISK_FLOOR, DISK_WHOLE, DISK_WARN = cm.MIN_FREE_BYTES, cm.WHOLE_RUN_MIN_FREE_BYTES, cm.CACHE_WARN_FREE_BYTES
DISK_EMPTY = {
    "empty_mapping": {},
    "package_no_files": {"p": {}},
    "file_no_lines": {"p": {"a.go": set()}},
    "lines_only_in_ungated_package": {"q": {"z.go": {3}}},
}


class DiskBase(unittest.TestCase):
    def setUp(self):
        self.d = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.d, True)
        os.mkdir(self.d + "/p")
        with open(self.d + "/p/a.go", "w") as f:
            f.write("package p\n" + "\n" * 20)
        self.eq = self.d + "/eq.txt"
        open(self.eq, "w").close()
        self.calls = []

    def git(self):
        env = dict(os.environ, GIT_AUTHOR_NAME="qa", GIT_AUTHOR_EMAIL="qa@example.invalid",
                   GIT_COMMITTER_NAME="qa", GIT_COMMITTER_EMAIL="qa@example.invalid")
        for c in (["init", "-q"], ["add", "-A"], ["commit", "-q", "-m", "x", "--no-verify"]):
            subprocess.run(["git", "-c", "core.hooksPath=/dev/null"] + c, cwd=self.d, check=True, env=env,
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)

    def go(self, scope, free, packages=("./p/",)):
        def r(pkg):
            self.calls.append(pkg); return DISK_GOOD
        o, e = io.StringIO(), io.StringIO()
        rc = cm.run(self.eq, packages=list(packages), runner=r, out=o, err=e, root=self.d,
                    free_bytes=free, cache_bytes=0, scope=scope, stamp_path=self.d + "/stamp")
        return rc, o.getvalue(), e.getvalue()

    def assertNothingMutated(self, rc, out, err):
        self.assertEqual(rc, 0, err)
        self.assertEqual(self.calls, [])
        self.assertIn("nothing was mutated", out)
        self.assertIn(DISK_H[:12], out)
        self.assertIsNone(DISK_WORDS.search(err), err)
        self.assertEqual(err, "")
        first = out.splitlines()[0]
        self.assertIn("nothing was mutated", first)
        self.assertIn(DISK_H[:12], first)
        self.assertIsNone(DISK_WORDS.search(out), out)


# VTT-1387
class DiskNothingMutatedTest(DiskBase):
    def test_every_empty_shape_at_every_disk_level(self):
        levels = {"zero": 0, "one_byte": 1, "just_under_floor": DISK_FLOOR - 1, "at_floor": DISK_FLOOR,
                  "between_floor_and_warn": (DISK_FLOOR + DISK_WARN) // 2, "just_under_warn": DISK_WARN - 1,
                  "under_whole_floor": DISK_WHOLE - 1, "plenty": DISK_WARN * 4, "negative": -1}
        for sname, mapping in DISK_EMPTY.items():
            for lname, free in levels.items():
                with self.subTest(shape=sname, free=lname):
                    self.calls = []
                    self.assertNothingMutated(*self.go((DISK_H, mapping), free))

    def test_disk_is_not_read(self):
        def boom(*a, **k):
            raise AssertionError("free disk was read")
        saved = cm._free
        cm._free = boom
        try:
            for sname, mapping in DISK_EMPTY.items():
                with self.subTest(shape=sname):
                    self.calls = []
                    self.assertNothingMutated(*self.go((DISK_H, mapping), None))
        finally:
            cm._free = saved

    def test_output_same_whatever_the_disk(self):
        a = self.go((DISK_H, {}), 0)
        b = self.go((DISK_H, {}), DISK_WARN * 4)
        self.assertEqual(a, b)

    def test_preceding_checks_still_apply_wrong_package_name(self):
        with open(self.d + "/p/a.go", "w") as f:
            f.write("package other\n")
        rc, out, err = self.go((DISK_H, {}), 0)
        self.assertEqual(rc, 1, out)
        self.assertEqual(self.calls, [])
        self.assertIsNone(DISK_WORDS.search(err), err)

    def test_preceding_checks_still_apply_malformed_entry(self):
        with open(self.eq, "w") as f:
            f.write("this is not an adjudication entry @@@ ???\n")
        rc, out, err = self.go((DISK_H, {}), 0)
        self.assertEqual(rc, 1, out)
        self.assertEqual(self.calls, [])
        self.assertIsNone(DISK_WORDS.search(err), err)

    def test_preceding_checks_still_apply_symlink(self):
        os.mkdir(self.d + "/real")
        with open(self.d + "/real/a.go", "w") as f:
            f.write("package real\n")
        shutil.rmtree(self.d + "/p")
        os.symlink(self.d + "/real", self.d + "/p")
        rc, out, err = self.go((DISK_H, {}), 0)
        self.assertEqual(rc, 1, out)
        self.assertEqual(self.calls, [])


class DiskChangedLinesTest(DiskBase):
    S = (DISK_H, {"p": {"a.go": {10}}})

    def refused(self, free, floor):
        rc, out, err = self.go(self.S, free)
        self.assertEqual(rc, 1)
        self.assertEqual(self.calls, [])
        self.assertIn("%.1f GiB" % (free / 2**30), err)
        self.assertIn("%d GiB" % (floor // 2**30), err)
        self.assertNotIn("nothing was mutated", out)

    def test_refused_at_zero(self): self.refused(0, DISK_FLOOR)
    def test_refused_just_under_floor(self): self.refused(DISK_FLOOR - 1, DISK_FLOOR)

    def test_runs_at_floor_with_warning(self):
        rc, out, err = self.go(self.S, DISK_FLOOR)
        self.assertEqual((rc, self.calls), (0, ["./p/"]), err)
        self.assertRegex(err, DISK_WORDS)

    def test_warned_between_floor_and_mark(self):
        rc, out, err = self.go(self.S, (DISK_FLOOR + DISK_WARN) // 2)
        self.assertEqual((rc, self.calls), (0, ["./p/"]), err)
        self.assertRegex(err, DISK_WORDS)
        self.assertIn("warning", err.lower())

    def test_not_under_the_whole_runs_floor(self):
        self.assertLess(DISK_FLOOR, DISK_WHOLE)
        rc, out, err = self.go(self.S, DISK_WHOLE - 1)
        self.assertEqual((rc, self.calls), (0, ["./p/"]), err)

    def test_silent_above_mark(self):
        rc, out, err = self.go(self.S, DISK_WARN * 4)
        self.assertEqual((rc, self.calls, err), (0, ["./p/"], ""))

    def test_disk_is_read_when_a_line_is_held(self):
        seen = []
        saved = cm._free
        cm._free = lambda *a, **k: (seen.append(a), 0)[1]
        try:
            rc, out, err = self.go(self.S, None)
        finally:
            cm._free = saved
        self.assertTrue(seen)
        self.assertEqual((rc, self.calls), (1, []))

    def test_mixed_scope_one_empty_one_changed_is_refused(self):
        os.mkdir(self.d + "/q")
        with open(self.d + "/q/b.go", "w") as f:
            f.write("package q\n")
        rc, out, err = self.go((DISK_H, {"q": {}, "p": {"a.go": {10}}}), 0, ("./p/", "./q/"))
        self.assertEqual((rc, self.calls), (1, []))
        self.assertRegex(err, DISK_WORDS)


class DiskWholeRunTest(DiskBase):
    def setUp(self):
        super().setUp(); self.git()

    def refused(self, free):
        rc, out, err = self.go(None, free)
        self.assertEqual(rc, 1)
        self.assertEqual(self.calls, [])
        self.assertIn("%.1f GiB" % (free / 2**30), err)
        self.assertIn("%d GiB" % (DISK_WHOLE // 2**30), err)

    def test_refused_at_zero(self): self.refused(0)
    def test_refused_just_under_whole_floor(self): self.refused(DISK_WHOLE - 1)
    def test_refused_between_the_two_floors(self): self.refused((DISK_FLOOR + DISK_WHOLE) // 2)

    def test_warned_between_whole_floor_and_mark(self):
        rc, out, err = self.go(None, (DISK_WHOLE + DISK_WARN) // 2)
        self.assertEqual((rc, self.calls), (0, ["./p/"]), err)
        self.assertRegex(err, DISK_WORDS)
        self.assertIn("%d GiB" % (DISK_WHOLE // 2**30), err)

    def test_silent_above_mark(self):
        rc, out, err = self.go(None, DISK_WARN * 4)
        self.assertEqual((rc, self.calls, err), (0, ["./p/"], ""))


if __name__ == "__main__":
    unittest.main()
