package itest

import (
	"testing"

	"icesvc/internal/domain"
)

func TestFailedBatchCannotBeFailedAgain(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	batch, _ := chainToExecutingBatch(t, s, f)
	first, err := s.Batches.Fail(chainCtx, batch.ID, batch.Version, "调度甲", "首次设备异常", 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Batches.Fail(chainCtx, first.ID, first.Version, "调度乙", "重复上报", 3); err == nil {
		t.Fatalf("已处于 failed 的批次不得再次执行 failed 状态转换")
	}
	got, err := s.Batches.Get(chainCtx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.BatchFailed || got.Version != first.Version {
		t.Fatalf("拒绝重复失败后批次事实被改写: %+v", got)
	}
	runs, err := s.Repos.Jobs.List(chainCtx, "", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].DedupeKey != "batch-recheck-1" {
		t.Fatalf("重复失败不得改变重试队列: %+v", runs)
	}
}

func TestInitialBatchFailureControl(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	batch, _ := chainToExecutingBatch(t, s, f)
	got, err := s.Batches.Fail(chainCtx, batch.ID, batch.Version, "调度甲", "设备异常", 3)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.BatchFailed || got.Version != batch.Version+1 {
		t.Fatalf("首次失败转换异常: %+v", got)
	}
	runs, err := s.Repos.Jobs.List(chainCtx, domain.JobPending, 0, 10)
	if err != nil || len(runs) != 1 {
		t.Fatalf("首次失败应生成一条重试作业: %+v err=%v", runs, err)
	}
}
