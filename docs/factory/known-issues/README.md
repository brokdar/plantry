# Known issues

Long-running problems and decisions an agent must know before it works on an
area. Search here before a fix (`grep -ril <word> docs/factory/known-issues`);
when your problem matches a note, follow its decision instead of a new
workaround, and link the note in the PR. A correction from the owner or a
reviewer that will recur becomes a note here (any agent may add one), plus a
check (a test, a lint or a check step) where one can be written.

One file per issue, `KI-<n>-<slug>.md`:

    # KI-<n>: <short name>
    Status: open | resolved
    Decision: <what was decided>, <who>, <date>
    Why: <reason>
    Do: <what an agent does when it meets this>
    Rejected: <approaches not to propose again>
