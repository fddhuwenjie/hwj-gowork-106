package itest

import (
    "testing"

    "icesvc/internal/domain"
)

func TestAcknowledgedWarningCanClose(t *testing.T) {
    s := newStack(t)
    f := s.setupFixture(t)
    if _, err := s.Observations.Record(chainCtx, &domain.Observation{StationID: f.StationID, SectionID: f.Section1, ObservedAt: testBase, ThicknessMM: 22, TemperatureC: -4, WindMS: 5, HumidityPct: 90}, "tester"); err != nil { t.Fatal(err) }
    if _, err := s.Warnings.ScanOnce(chainCtx); err != nil { t.Fatal(err) }
    ws, err := s.Warnings.List(chainCtx, domain.WarningOpen, 0, 0, 10)
    if err != nil || len(ws) != 1 { t.Fatalf("预警准备失败: %+v %v", ws, err) }
    ack, err := s.Warnings.Ack(chainCtx, ws[0].ID, "运检甲")
    if err != nil || ack.Status != domain.WarningAcknowledged { t.Fatalf("确认失败: %+v %v", ack, err) }
    closed, err := s.Warnings.Close(chainCtx, ack.ID, "运检乙")
    if err != nil { t.Fatalf("已确认预警闭环应成功: %v", err) }
    if closed.Status != domain.WarningClosed || closed.ClosedAt == nil { t.Fatalf("闭环状态或时间错误: %+v", closed) }
}
