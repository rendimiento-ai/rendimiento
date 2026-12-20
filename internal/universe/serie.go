package universe

import (
	"context"
	"time"
)

// Serie runs a PromQL range query that gives one series at most and returns
// its values in order; none when nothing was measured. The steps' measures
// (package medida) read what a pod used with it.
func (m *Metrics) Serie(ctx context.Context, q string, start, end time.Time, step time.Duration) ([]float64, error) {
	res, err := m.queryRange(ctx, q, start, end, step)
	if err != nil || len(res) == 0 {
		return nil, err
	}
	out := make([]float64, 0, len(res[0].points))
	for _, p := range res[0].points {
		out = append(out, p.value)
	}
	return out, nil
}
