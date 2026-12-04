package perftest

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

const MaxWorkerShards = 256

var (
	ErrInvalidShard              = errors.New("performance test worker shard is invalid")
	ErrDistributedLifecycle      = errors.New("distributed setup and teardown require an external coordinator")
	ErrInsufficientShardCapacity = errors.New("workload capacity is smaller than the requested worker count")
)

// ShardPlans deterministically partitions a validated source plan into worker
// plans. It performs no network I/O and intentionally does not implement a
// remote worker transport. groupID must be unique for the coordinated run and
// is used by opt-in correlation headers.
//
// Setup and teardown are rejected: a coordinator must execute those exactly
// once and provide their resolved state before creating worker plans. This
// prevents duplicated lifecycle side effects from being hidden by the helper.
func ShardPlans(source Plan, workerCount int, groupID string) ([]Plan, error) {
	if workerCount < 1 || workerCount > MaxWorkerShards {
		return nil, fmt.Errorf("%w: worker count must be between 1 and %d", ErrInvalidShard, MaxWorkerShards)
	}
	if !validGroupID(groupID) {
		return nil, fmt.Errorf("%w: group id must contain 1-128 safe identifier characters", ErrInvalidShard)
	}
	ownedSource, err := clonePlan(source)
	if err != nil {
		return nil, err
	}
	source = normalizePlan(ownedSource)
	if source.Shard != nil {
		return nil, fmt.Errorf("%w: source plan is already sharded", ErrInvalidShard)
	}
	if len(source.Setup) > 0 || len(source.Teardown) > 0 {
		return nil, ErrDistributedLifecycle
	}
	sourceLimits := DefaultLimits()
	// Coordinator plans describe aggregate capacity; only each generated worker
	// must fit one process's memory admission budget.
	sourceLimits.MaxEstimatedRunBytes = int64(^uint64(0) >> 1)
	if err := validatePlan(source, sourceLimits); err != nil {
		return nil, err
	}
	if err := validateShardCapacity(source, workerCount); err != nil {
		return nil, err
	}
	sourceFingerprint, err := executionFingerprintNormalized(source)
	if err != nil {
		return nil, err
	}
	shards := make([]Plan, workerCount)
	stageOffsets := sourceStageIterationOffsets(source)
	stageVUProfiles := sourceStageVUProfiles(source)
	for workerIndex := 0; workerIndex < workerCount; workerIndex++ {
		plan, err := clonePlan(source)
		if err != nil {
			return nil, err
		}
		for stageIndex := range plan.Workload.Stages {
			partitionStage(&plan.Workload.Stages[stageIndex], stageOffsets[stageIndex], workerIndex, workerCount)
		}
		plan.Shard = &WorkerShard{
			GroupID:               groupID,
			Index:                 workerIndex,
			Count:                 workerCount,
			SourceFingerprint:     sourceFingerprint,
			StageIterationOffsets: append([]uint64(nil), stageOffsets...),
			StageVUProfiles:       append([]ShardVUProfile(nil), stageVUProfiles...),
		}
		executionFingerprint, err := executionFingerprintNormalized(plan)
		if err != nil {
			return nil, err
		}
		plan.Shard.ExecutionFingerprint = executionFingerprint
		if err := validatePlan(plan, DefaultLimits()); err != nil {
			return nil, fmt.Errorf("%w: generated worker %d: %v", ErrInvalidShard, workerIndex, err)
		}
		shards[workerIndex] = plan
	}
	return shards, nil
}

func sourceStageVUProfiles(plan Plan) []ShardVUProfile {
	profiles := make([]ShardVUProfile, len(plan.Workload.Stages))
	for index, stage := range plan.Workload.Stages {
		if stage.Model == WorkloadRampingVUs {
			profiles[index] = ShardVUProfile{StartVUs: stage.StartVUs, TargetVUs: stage.TargetVUs}
		}
	}
	return profiles
}

func sourceStageIterationOffsets(plan Plan) []uint64 {
	offsets := make([]uint64, len(plan.Workload.Stages))
	var offset uint64
	for index, stage := range plan.Workload.Stages {
		offsets[index] = offset
		reserved := plannedStageIterations(stage)
		if reserved == 0 {
			// Closed-model duration stages have no static request count. Reserve a
			// full range so IDs cannot overlap a later stage.
			reserved = DefaultLimits().MaxIterations
		}
		offset += uint64(reserved)
	}
	return offsets
}

func validateShardCapacity(plan Plan, workerCount int) error {
	for index, stage := range plan.Workload.Stages {
		if stage.Iterations > 0 && stage.Iterations < int64(workerCount) {
			return fmt.Errorf("%w: stage[%d] iterations=%d workers=%d", ErrInsufficientShardCapacity, index, stage.Iterations, workerCount)
		}
		var capacity int
		switch stage.Model {
		case WorkloadConstantVUs:
			capacity = stage.VUs
		case WorkloadRampingVUs:
			capacity = max(stage.StartVUs, stage.TargetVUs)
		case WorkloadConstantArrivalRate, WorkloadRampingArrivalRate:
			capacity = stage.MaxVUs
		}
		if capacity < workerCount {
			return fmt.Errorf("%w: stage[%d] capacity=%d workers=%d", ErrInsufficientShardCapacity, index, capacity, workerCount)
		}
	}
	return nil
}

func partitionStage(stage *Stage, offset uint64, workerIndex, workerCount int) {
	if stage.Iterations > 0 {
		stage.Iterations = partitionRangeInt64(int64(offset), stage.Iterations, workerIndex, workerCount)
	}
	switch stage.Model {
	case WorkloadConstantVUs:
		stage.VUs = partitionInt(stage.VUs, workerIndex, workerCount)
	case WorkloadRampingVUs:
		stage.StartVUs = partitionInt(stage.StartVUs, workerIndex, workerCount)
		stage.TargetVUs = partitionInt(stage.TargetVUs, workerIndex, workerCount)
	case WorkloadConstantArrivalRate:
		// Arrival rates remain global. The engine deterministically assigns
		// global offer ordinals to workers; only local execution capacity is
		// partitioned here.
		stage.MaxVUs = partitionInt(stage.MaxVUs, workerIndex, workerCount)
	case WorkloadRampingArrivalRate:
		stage.MaxVUs = partitionInt(stage.MaxVUs, workerIndex, workerCount)
	}
}

func partitionInt(total, index, count int) int {
	return total/count + boolInt(index < total%count)
}

func partitionInt64(total int64, index, count int) int64 {
	workers := int64(count)
	return total/workers + int64(boolInt(int64(index) < total%workers))
}

func partitionRangeInt64(offset, total int64, index, count int) int64 {
	return partitionInt64(offset+total, index, count) - partitionInt64(offset, index, count)
}

func plannedStageIterations(stage Stage) int64 {
	if stage.Iterations > 0 {
		return stage.Iterations
	}
	switch stage.Model {
	case WorkloadConstantArrivalRate:
		return int64(math.Ceil(stage.RatePerSecond * float64(stage.DurationMS) / 1000))
	case WorkloadRampingArrivalRate:
		return int64(math.Ceil(((stage.StartRatePerSecond + stage.TargetRatePerSecond) / 2) * float64(stage.DurationMS) / 1000))
	default:
		return 0
	}
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func validateWorkerShard(plan Plan, limits Limits) error {
	shard := plan.Shard
	if shard == nil {
		return nil
	}
	if shard.Count < 1 || shard.Count > MaxWorkerShards || shard.Index < 0 || shard.Index >= shard.Count || !validGroupID(shard.GroupID) {
		return invalid("shard metadata is out of range")
	}
	if len(plan.Setup) > 0 || len(plan.Teardown) > 0 {
		return invalid("sharded plans cannot execute setup or teardown without a coordinator")
	}
	if !validFingerprint(shard.SourceFingerprint) || !validFingerprint(shard.ExecutionFingerprint) {
		return invalid("shard fingerprints must be lowercase SHA-256 values")
	}
	if len(shard.StageIterationOffsets) != len(plan.Workload.Stages) || len(shard.StageIterationOffsets) == 0 || shard.StageIterationOffsets[0] != 0 {
		return invalid("shard stage iteration offsets do not match the workload")
	}
	if len(shard.StageVUProfiles) != len(plan.Workload.Stages) {
		return invalid("shard stage VU profiles do not match the workload")
	}
	// Offsets are serialized as JSON numbers, converted to int64 by the
	// partition helpers, and incremented by as much as one run's iteration
	// budget by the engine. Reserve that entire execution range up front.
	maxOffset := maxJSONSafeInteger - limits.MaxIterations
	if maxOffset < 0 {
		return invalid("shard iteration range exceeds the JSON-safe integer limit")
	}
	for _, offset := range shard.StageIterationOffsets {
		if offset > uint64(maxOffset) {
			return invalid("shard stage iteration offsets must leave JSON-safe room for %d iterations", limits.MaxIterations)
		}
	}
	for index := 1; index < len(shard.StageIterationOffsets); index++ {
		if shard.StageIterationOffsets[index] <= shard.StageIterationOffsets[index-1] {
			return invalid("shard stage iteration offsets must be strictly increasing")
		}
	}
	for index, stage := range plan.Workload.Stages {
		profile := shard.StageVUProfiles[index]
		if stage.Model != WorkloadRampingVUs {
			if profile.StartVUs != 0 || profile.TargetVUs != 0 {
				return invalid("shard stage VU profile is set for a non-ramping stage")
			}
			continue
		}
		if profile.StartVUs < 0 || profile.TargetVUs < 0 || profile.StartVUs > DefaultLimits().MaxVUs || profile.TargetVUs > DefaultLimits().MaxVUs || (profile.StartVUs == 0 && profile.TargetVUs == 0) {
			return invalid("shard stage VU profile is out of range")
		}
		if stage.StartVUs != partitionInt(profile.StartVUs, shard.Index, shard.Count) || stage.TargetVUs != partitionInt(profile.TargetVUs, shard.Index, shard.Count) {
			return invalid("shard stage VU profile does not match the worker partition")
		}
	}
	want, err := executionFingerprintNormalized(plan)
	if err != nil || want != shard.ExecutionFingerprint {
		return invalid("shard execution fingerprint does not match the plan")
	}
	return nil
}

func validGroupID(value string) bool {
	if len(value) < 1 || len(value) > 128 {
		return false
	}
	for _, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == ':' || r == '-') {
			return false
		}
	}
	return true
}

func validFingerprint(value string) bool {
	if len(value) != 64 {
		return false
	}
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != 32 {
		return false
	}
	return value == fmt.Sprintf("%x", decoded)
}

func clonePlan(plan Plan) (Plan, error) {
	encoded, err := json.Marshal(plan)
	if err != nil {
		return Plan{}, fmt.Errorf("clone performance plan: %w", err)
	}
	var cloned Plan
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&cloned); err != nil {
		return Plan{}, fmt.Errorf("clone performance plan: %w", err)
	}
	return cloned, nil
}
