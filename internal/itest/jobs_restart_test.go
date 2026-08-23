package itest

import (
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/jobs"
)

// TestWarningScanRestartRecovery 预警扫描游标落库：进程重启后续扫不重复。
func TestWarningScanRestartRecovery(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "restart.db")
	clk := clock.NewFake(testBase)

	s1 := newStackOnPath(t, dbPath, clk)
	f := s1.setupFixture(t)
	if _, err := s1.Observations.Record(chainCtx, &domain.Observation{
		StationID: f.StationID, SectionID: f.Section1, ObservedAt: testBase,
		ThicknessMM: 18, TemperatureC: -3, WindMS: 5, HumidityPct: 88,
	}, "tester"); err != nil {
		t.Fatal(err)
	}
	created, err := s1.Warnings.ScanOnce(chainCtx)
	if err != nil || created != 1 {
		t.Fatalf("首次扫描应生成 1 条预警, created=%d err=%v", created, err)
	}
	// 模拟进程退出
	s1.Store.Close()

	// 重启：同一 DB 文件，新服务实例
	s2 := newStackOnPath(t, dbPath, clk)
	created, err = s2.Warnings.ScanOnce(chainCtx)
	if err != nil || created != 0 {
		t.Fatalf("重启后续扫不得重复生成预警, created=%d err=%v", created, err)
	}
	// 新观测继续被扫描
	if _, err := s2.Observations.Record(chainCtx, &domain.Observation{
		StationID: f.StationID, SectionID: f.Section1, ObservedAt: testBase.Add(time.Hour),
		ThicknessMM: 21, TemperatureC: -4, WindMS: 6, HumidityPct: 90,
	}, "tester"); err != nil {
		t.Fatal(err)
	}
	created, err = s2.Warnings.ScanOnce(chainCtx)
	if err != nil || created != 1 {
		t.Fatalf("重启后应继续增量扫描, created=%d err=%v", created, err)
	}
}

// TestFailedJobRetryAndRecovery 失败作业重试：指数退避、读数补齐后成功、重启后继续。
func TestFailedJobRetryAndRecovery(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "retry.db")
	clk := clock.NewFake(testBase)
	s := newStackOnPath(t, dbPath, clk)
	f := s.setupFixture(t)
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))

	batch, _ := chainToExecutingBatch(t, s, f)
	// 标记失败 → 入队重试作业
	batch, err := s.Batches.Fail(chainCtx, batch.ID, batch.Version, "调度长", "读数异常", 5)
	if err != nil {
		t.Fatal(err)
	}

	proc := jobs.NewRetryProcessor(s.Repos, clk, log, s.Batches)
	// 第一轮：读数未补齐 → 失败，attempts=1，安排退避
	if err := proc.RunOnce(chainCtx); err != nil {
		t.Fatal(err)
	}
	runs, _ := s.Repos.Jobs.List(chainCtx, domain.JobFailed, 0, 10)
	if len(runs) != 1 || runs[0].Attempts != 1 {
		t.Fatalf("期望 1 条 failed 且 attempts=1, 实际 %+v", runs)
	}
	nextRetry := runs[0].NextRetryAt
	if !nextRetry.After(clk.Now()) {
		t.Fatalf("失败必须安排未来重试时间")
	}

	// 未到退避时间：不执行
	clk.Advance(10 * time.Second)
	runsBefore, _ := s.Repos.Jobs.List(chainCtx, "", 0, 10)
	if err := proc.RunOnce(chainCtx); err != nil {
		t.Fatal(err)
	}
	runsAfter, _ := s.Repos.Jobs.List(chainCtx, "", 0, 10)
	if runsAfter[0].Attempts != runsBefore[0].Attempts {
		t.Fatalf("未到退避时间不得重试")
	}

	// 模拟重启：新处理器实例（作业记录仍在库中）
	s.Store.Close()
	s2 := newStackOnPath(t, dbPath, clk)
	proc2 := jobs.NewRetryProcessor(s2.Repos, clk, log, s2.Batches)

	// 补齐读数并推进时钟越过退避时间
	clk.Advance(31 * time.Second)
	for i, secID := range []int64{f.Section1, f.Section2} {
		if _, err := s2.Batches.AddReading(chainCtx, batch.ID, &domain.Reading{
			SectionID: secID, MeasuredAt: testBase.Add(2*time.Hour + time.Duration(i)*30*time.Minute),
			ThicknessMM: 2.0, MeasuredBy: "丁",
		}, "tester"); err != nil {
			t.Fatal(err)
		}
	}
	if err := proc2.RunOnce(chainCtx); err != nil {
		t.Fatal(err)
	}
	b, _ := s2.Batches.Get(chainCtx, batch.ID)
	if b.Status != domain.BatchSealed {
		t.Fatalf("读数补齐后重试应转 sealed, 实际 %s", b.Status)
	}
	done, _ := s2.Repos.Jobs.List(chainCtx, domain.JobDone, 0, 10)
	if len(done) != 1 {
		t.Fatalf("作业应标记 done")
	}
}

// TestJobDeadAfterMaxAttempts 超过最大重试次数标记 dead（保留审计）。
func TestJobDeadAfterMaxAttempts(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "dead.db")
	clk := clock.NewFake(testBase)
	s := newStackOnPath(t, dbPath, clk)
	f := s.setupFixture(t)
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))

	batch, _ := chainToExecutingBatch(t, s, f)
	if _, err := s.Batches.Fail(chainCtx, batch.ID, batch.Version, "调度长", "异常", 3); err != nil {
		t.Fatal(err)
	}
	proc := jobs.NewRetryProcessor(s.Repos, clk, log, s.Batches)
	for i := 0; i < 3; i++ {
		clk.Advance(5 * time.Minute)
		if err := proc.RunOnce(chainCtx); err != nil {
			t.Fatal(err)
		}
	}
	dead, _ := s.Repos.Jobs.List(chainCtx, domain.JobDead, 0, 10)
	if len(dead) != 1 {
		t.Fatalf("超过最大次数应标记 dead")
	}
	if dead[0].LastError == "" {
		t.Fatalf("dead 作业必须保留最后错误")
	}
}

// TestPermitExpireJob 许可到期作业。
func TestPermitExpireJob(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	batch := chainToSealedBatch(t, s, f)
	rs, err := s.Restorations.Apply(chainCtx, batch.ID, "戊", "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.Restorations.Review(chainCtx, rs.ID, rs.Version, "己", true, "", "tester")
	if err != nil {
		t.Fatal(err)
	}

	// 未到期：不处理
	n, err := s.Permits.ExpireDue(chainCtx)
	if err != nil || n != 0 {
		t.Fatalf("未到期不得处理, n=%d", n)
	}
	// 越过 24h TTL：到期
	s.Clk.Advance(25 * time.Hour)
	n, err = s.Permits.ExpireDue(chainCtx)
	if err != nil || n != 1 {
		t.Fatalf("到期处理 1 条, 实际 %d", n)
	}
	p, _ := s.Repos.Permits.Get(chainCtx, result.Permit.ID)
	if p.Status != domain.PermitExpired {
		t.Fatalf("许可应 expired, 实际 %s", p.Status)
	}
}

// TestPermitRevoke 许可撤销。
func TestPermitRevoke(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	batch := chainToSealedBatch(t, s, f)
	rs, _ := s.Restorations.Apply(chainCtx, batch.ID, "戊", "", "tester")
	result, err := s.Restorations.Review(chainCtx, rs.ID, rs.Version, "己", true, "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Permits.Revoke(chainCtx, result.Permit.ID, result.Permit.Version, "调度长", "现场异常")
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != domain.PermitRevoked || p.RevokeReason == "" {
		t.Fatalf("许可撤销失败: %+v", p)
	}
	// 重复撤销 → 非法转换
	if _, err := s.Permits.Revoke(chainCtx, p.ID, p.Version, "调度长", "再次"); err == nil {
		t.Fatalf("重复撤销必须失败")
	}
}

// TestUpcomingJob 临期作业扫描入队（幂等去重）。
func TestUpcomingJob(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))

	// 窗口 2 小时后开始，无措施 → 入队
	tk := makeTicket(t, s, f, "T-UP", testBase.Add(2*time.Hour), testBase.Add(5*time.Hour))
	if _, err := s.Tickets.Approve(chainCtx, tk.ID, tk.Version, "调度长"); err != nil {
		t.Fatal(err)
	}
	run := jobs.NewUpcomingJob(s.Repos, s.Clk, 24, 5, log)
	if err := run(chainCtx); err != nil {
		t.Fatal(err)
	}
	runs, _ := s.Repos.Jobs.List(chainCtx, domain.JobPending, 0, 10)
	if len(runs) != 1 || runs[0].Kind != domain.JobKindUpcomingReminder {
		t.Fatalf("应入队 1 条临期提醒, 实际 %+v", runs)
	}
	// 再扫：去重不重复入队
	if err := run(chainCtx); err != nil {
		t.Fatal(err)
	}
	runs, _ = s.Repos.Jobs.List(chainCtx, domain.JobPending, 0, 10)
	if len(runs) != 1 {
		t.Fatalf("去重失败, 实际 %d 条", len(runs))
	}
}

// TestUpcomingJobSkipsCancelledTicket 撤销已审批作业票后，临期扫描不再重复入队，
// 已入队的提醒在重试时被安全跳过（票已非 approved）。
func TestUpcomingJobSkipsCancelledTicket(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))

	tk := makeTicket(t, s, f, "T-UP-CANCEL", testBase.Add(2*time.Hour), testBase.Add(5*time.Hour))
	tk, err := s.Tickets.Approve(chainCtx, tk.ID, tk.Version, "调度长")
	if err != nil {
		t.Fatal(err)
	}
	// Approve 会推进版本，撤销须使用审批后返回的最新版本。
	run := jobs.NewUpcomingJob(s.Repos, s.Clk, 24, 5, log)
	if err := run(chainCtx); err != nil {
		t.Fatal(err)
	}
	before, _ := s.Repos.Jobs.List(chainCtx, domain.JobPending, 0, 10)
	if len(before) != 1 {
		t.Fatalf("应入队 1 条提醒, 实际 %d", len(before))
	}

	// 撤销已审批票后再扫：不新增提醒
	tk, err = s.Tickets.Cancel(chainCtx, tk.ID, tk.Version, "调度长", "窗口取消")
	if err != nil {
		t.Fatalf("撤销失败: %v", err)
	}
	if err := run(chainCtx); err != nil {
		t.Fatal(err)
	}
	after, _ := s.Repos.Jobs.List(chainCtx, domain.JobPending, 0, 10)
	if len(after) != 1 {
		t.Fatalf("撤销后不应重复入队, 实际 %d", len(after))
	}

	// 已入队提醒重试：票已非 approved，应被安全跳过（返回 nil，标记完成）
	proc := jobs.NewRetryProcessor(s.Repos, s.Clk, log, s.Batches)
	if err := proc.RunOnce(chainCtx); err != nil {
		t.Fatalf("撤销后处理已入队提醒不应失败: %v", err)
	}
	dead, _ := s.Repos.Jobs.List(chainCtx, domain.JobDead, 0, 10)
	if len(dead) != 0 {
		t.Fatalf("撤销后已入队提醒不应判为 dead, 实际 %d", len(dead))
	}
}
