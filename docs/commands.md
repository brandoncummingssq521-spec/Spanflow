# Command reference

All commands accept explicit local paths, relative to the caller's working directory unless specified otherwise. Use trusted projects and approved inputs. The executable has no automatic update or download step.

## Exit status

| Status | Meaning |
| --- | --- |
| 0 | Successful operation |
| 1 | No literal matches, unresolved symbol, Ruff diagnostics, note issues, or at least one failed media file |
| 2 | Usage, unsupported input, missing dependency or execution error |
| 124 | Git or Ruff timeout |

A failed Git, Ruff or trusted script invocation can propagate its own exit status. Media timeouts appear as 124 in the file result with process status 1. For multi-file text and hash operations, individual errors are reported on stderr with the input position. Other successful results remain available. Check the exit status as well as stdout.

## Project context

**start [DIR] [--brief | --brief-file FILE] [--no-git]** lists recognized top-level names only. It includes up to 30 lines of STATUS.md and optionally BRIEF.md. The optional brief file must be Markdown inside the project. No private memory store is required. A root .git entry enables a short status with optional locks and filesystem monitor disabled. Git gets 45 seconds. Use --no-git when inspecting an unfamiliar directory. Avoid repositories with untrusted Git filters or configuration.

**code FILE SYMBOL... [--lines N]** accepts .py and .pyi. Use qualified names such as Reader.fetch to disambiguate. Identical spans and nested ranges already covered by a parent are emitted once. Missing and ambiguous queries return up to 12 candidates. Default 80 lines per definition, N=0 for all lines, otherwise N must be at least 2. Syntax support follows your Python interpreter.

## Native text and data operations

**find TEXT FILE...** is a case-sensitive single-line literal search. Each group begins with FILE:FROM-TO @HITS. Adjacent two-line context windows are merged. Use a regex search tool for patterns or recursive traversal.

**lines FILE:FROM-TO...** uses one-based inclusive indices. A header FILE:FROM-TO/TOTAL precedes the original lines. An end past EOF is clipped, a start past EOF fails. Adjacent ranges using exactly the same file argument reuse one read, including repeated or reversed requests. A later process always reads fresh data. UTF-8 BOM is removed and CRLF is normalized. Blank lines are retained.

Both commands support common source and text extensions, UTF-8 with LF or CRLF, up to 32 MiB and one million newline characters per file. The extension list is in internal/peek/peek.go. Large outputs are not silently truncated.

**json FILE POINTER...** reads a .json document of up to 32 MiB. Use slash-prefixed JSON Pointers. Escape a literal slash as ~1 and a tilde as ~0. Use decimal zero-based array indices without leading zeros. For example, /a~1b/0 selects element zero of the key a/b. Results are an array in query order. Numbers retain their literal precision. Object field order can change. A missing field fails the entire request. A JSON null is valid. Avoid documents with duplicate keys.

**hash FILE...** streams each file completely, printing byte count, SHA-256 and the supplied path. Compare against a trusted digest. File identity alone does not verify quality or origin.

## Optional tools

**check [--isolated] [--keep] [--] FILE...** accepts explicit .py and .pyi files. Ruff runs once with cache disabled and JSON output. No fixes are requested. Project configuration applies unless --isolated is passed. The report groups by rule, with up to five locations and one example per rule. The fixes map preserves Ruff's applicability labels. The timeout is 120 seconds.

On issues, warnings, errors or --keep, raw points to a file in a fresh spanflow-ruff-* directory in the system temporary folder. Stderr, if present, is saved alongside it. Reports may contain source fragments. Manage their retention locally.

**media FILE...** requires ffprobe with the fd protocol. Check with `ffprobe -v error -protocols`. Each local regular file is opened by Spanflow and provided on stdin. No URL input or alternate protocols. Results keep input order with up to four probes in flight. Each gets 45 seconds. The result uses the first non-cover video and first audio track. Size accounts for quarter-turn rotation. Duration is in milliseconds, fps is rounded to three decimal places, hz is the audio sample rate. Static images omit duration and fps. For full stream details, use a dedicated media inspector.

## Notebook checks

**vault-check DIR** walks an explicitly chosen Markdown directory. Hidden entries, node_modules, symlinks, some sensitive-looking names and the generated index are skipped. It recognizes common wiki links, aliases and fragments. Matching is case-sensitive. It checks relative paths, root-relative names without an initial slash, then unique basenames. Common image/PDF attachments and basic fenced blocks are ignored. It shows at most 20 issues with an omitted count. This lightweight parser does not implement every Markdown dialect, plugin, heading or block reference.

**--write-index** generates SPANFLOW_INDEX.md in that folder before checking links. It refuses index symlinks and existing files without its generated marker. Do not point it at a notebook where you have no write permission.

**--write-index --trusted-scripts ABSOLUTE_DIR** replaces the built-in operation with your own update_index.py followed by lint_vault.py from the specified directory. Both must exist. Nonzero status from the first stops the second. Python runs in the chosen note directory, in isolated mode without third-party site packages. This opt-in mode executes arbitrary code with your permissions. It can write other files and is not subject to the built-in index safeguards. Review both scripts, dependencies and destination before use. No project scripts are loaded automatically.
