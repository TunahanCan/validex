# Performance observability and sharding contracts

`perftest` provides building blocks for coordinated workers; it does **not**
provide a remote worker transport, service discovery, authentication, clock
synchronization, or artifact storage.

## Correlation

Set `plan.correlation.enabled` to inject bounded run, iteration, VU, step, and
(for sharded plans) worker headers. Header names have safe defaults and are
validated for duplicates and conflicts with request headers. An embedding host
can add tracing-vendor headers with `ManagerOptions.CorrelationHook`. Hook
values and hook errors are never persisted in reports or samples.

Generator telemetry in each snapshot is an instantaneous process-wide view,
not per-run resource accounting. It includes goroutine count and Go heap/system
memory on every supported Go platform.

## Worker plans

`ShardPlans` deterministically partitions VU counts, arrival offer ordinals,
maximum VUs, and finite iteration counts. Arrival-rate fields remain the global
target in each worker plan; the shard-aware scheduler assigns each global offer
ordinal to exactly one worker. Ramping-VU workers retain the source ramp
endpoints and partition the globally rounded desired VU count at every point,
so rounding each worker independently cannot distort a low-VU curve. Global
iteration and VU identifiers use a worker stride, so feeder selection and
correlation identities remain unique across workers. Every worker plan carries
both the source fingerprint and an execution fingerprint verified before local
execution.

Setup and teardown are rejected when creating shards. A future coordinator
must run lifecycle steps exactly once and distribute resolved state; silently
running them on every worker would duplicate side effects.

`MergeReports` only combines terminal, uniquely indexed reports from the same
group after matching the recorded source and execution fingerprints. These
fingerprints detect accidental/mismatched inputs; they are not signatures or a
remote-worker authentication mechanism. The merge requires histogram
buckets so it can recompute aggregate percentiles instead of averaging
percentiles. Missing workers are rejected unless `AllowPartial` is explicit.
Samples and time buckets stay bounded.
Coordinators should also set `ExpectedGroupID` and
`ExpectedSourceFingerprint` in `MergeOptions`; remote authenticity still has
to come from the future transport layer.

Aggregate offered, achieved, and request rates use their total counters divided
by the aggregate worker wall window (earliest worker start through latest worker
finish). Accordingly, aggregate `offerDurationMs` and `loadDurationMs` both
describe that wall window; worker-local offer durations are not summed or
reduced with `max`, which would misstate rates when worker starts are staggered.
Aggregate max-active-VU and max-in-flight fields are sums of worker peaks, so
they are conservative upper bounds rather than a measured simultaneous global
peak; `concurrencyPeaksUpperBounds` makes that explicit.

Worker breakdown histograms are compact wire summaries. Scoped latency
threshold groups retain full histogram resolution; other multi-worker
breakdown percentiles may be approximate and the aggregate marks
`distributed_breakdown_percentile_resolution`. If the union of worker time
buckets exceeds the merge limit, it is deterministically sampled across the
whole window and marked `merged_time_buckets` instead of rejecting the run.

There is intentionally no claim that these helpers execute remotely. A remote
coordinator still needs a secure transport, worker leases/heartbeats, synchronized
start barriers, retry/idempotency rules, and artifact delivery.

## Stage thresholds

Request metrics are grouped by zero-based stage index in `metrics.byStage`.
`threshold.scope.stageIndex` can target request latency, error/success rate, or
check failure rate for one stage. Throughput and dropped-iteration thresholds
remain global because the current stage request grouping does not carry a
stage-specific duration/drop denominator; scoped variants are rejected rather
than reporting a misleading number.
