// Package clock 提供可注入时钟，便于测试时间相关逻辑。
package clock

import (
	"sync"
	"time"
)

// Clock 抽象当前时间来源。
type Clock interface {
	Now() time.Time
}

// Real 真实时钟。
type Real struct{}

// Now 返回当前 UTC 时间（截断到秒，便于持久化比较）。
func (Real) Now() time.Time { return time.Now().UTC().Truncate(time.Second) }

// Fake 假时钟，用于测试；并发安全。
type Fake struct {
	mu sync.Mutex
	t  time.Time
}

// NewFake 创建从指定时间出发的假时钟。
func NewFake(start time.Time) *Fake {
	return &Fake{t: start.UTC().Truncate(time.Second)}
}

// Now 返回假时钟当前时间。
func (f *Fake) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}

// Advance 将假时钟前进 d。
func (f *Fake) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t = f.t.Add(d)
}

// Set 直接设置假时钟时间。
func (f *Fake) Set(t time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t = t.UTC().Truncate(time.Second)
}
