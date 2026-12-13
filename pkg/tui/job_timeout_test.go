package tui

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/alswl/skm/skm/pkg/i18n"
	"github.com/alswl/skm/skm/pkg/jobs"
	"github.com/alswl/skm/skm/pkg/tui/components"
	"github.com/stretchr/testify/require"
)

func TestBackgroundTaskTimeoutLanguage(t *testing.T) {
	const name = "SYNTHETIC_TIMEOUT_JOB"
	const raw = name + ": timed out after 20ms"
	for _, tc := range []struct{ locale, timeout, cancel, failurePrefix string }{
		{"en", "task failed: " + raw, "cancel: " + name + " is already failed", "task failed: "},
		{"zh-CN", "任务失败：" + name + "：20ms 后超时", "取消任务：" + name + " 已经失败", "任务失败："},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			q := jobs.NewWithTimeout(2, 20*time.Millisecond)
			t.Cleanup(q.Close)
			m := &model{queue: q, translation: i18n.Startup(tc.locale, func(string) string { return "" }),
				keys: components.DefaultKeys(), width: 80, height: 24, showTasks: true}
			var result jobs.Result
			q.Submit(name, func(ctx context.Context) (any, error) {
				<-ctx.Done()
				return "discarded", ctx.Err()
			})
			select {
			case result = <-q.Results():
			case <-time.After(time.Second):
				t.Fatal("queue did not report the synthetic deadline")
			}
			require.EqualError(t, result.Err, raw)
			require.Nil(t, errors.Unwrap(result.Err))
			require.Nil(t, result.Value)
			encoded, err := json.Marshal(result)
			require.NoError(t, err)
			require.JSONEq(t, `{"ID":1,"Value":null,"Err":{}}`, string(encoded))
			require.Equal(t, jobs.JobFailed, q.Snapshot().Completed[0].State)

			view, _ := m.Update(jobDoneMsg{Result: result})
			require.Contains(t, view.View(), tc.timeout)

			m.handleTasksKey(runeKey('c'))
			require.Equal(t, tc.cancel, m.status)
			require.Equal(t, jobs.JobFailed, q.Snapshot().Completed[0].State)

			// A third-party error with the same English wording is opaque.
			external := errors.New(raw)
			m.Update(jobDoneMsg{Result: jobs.Result{ID: 2, Err: external}})
			require.Equal(t, tc.failurePrefix+raw, m.status)
		})
	}
}
