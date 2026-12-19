# Chef jobs

## Chef jobs

Capped work (COST-1): the run kinds in `chef.CappedKinds` (`chef_*`). Every capped run asks `chef.Guard.Check(kind, requested)` first: help (`chef_help`) always runs; otherwise no usable provider (`no_provider`) or the switch off (`off`) refuses; autonomous work also needs a priced model (`unpriced`, COST-3, `airun.Priced` with the overrides) and this month's capped spend (`airun.Spend` over `CappedKinds`, stored `cost_usd`) under `chef.monthly_cap` (`cap`); requested work at the cap runs with `Warn` (the caller shows the warning). `GET /api/chef/spend` returns `{month, spent_usd, cap_usd, at_cap}` (`Guard.Spent`).

Queued capped work goes through `chef.Runner` over `chef_jobs` (00056): `Enqueue(kind, payload, requested)` needs a handler for the kind; at most `chefJobConcurrency` (2) jobs run at once; each claimed job counts an attempt and asks the guard (refused → `skipped`, the reason in `error`); handler error → `failed`. Shutdown waits `chefShutdownWait`, then cancels: a cancelled job stays `running`, and `Start` (boot) puts running jobs back to `queued`, or `failed` once they reach `chefJobMaxAttempts` (3). Tests drive simulated days with `ProcessOne` (export_test.go) and a stored clock, never sleeps.
