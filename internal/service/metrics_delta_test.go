package service_test

import (
	"sort"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
)

// labelKeyOf 把 k1,v1,k2,v2... 规范化为排序后的标签键（只读快照用，不触发 registry 预建序列）。
func labelKeyOf(kvs ...string) string {
	pairs := make([]string, 0, len(kvs)/2)
	for i := 0; i+1 < len(kvs); i += 2 {
		pairs = append(pairs, kvs[i]+"="+kvs[i+1])
	}
	sort.Strings(pairs)
	return strings.Join(pairs, "\x00")
}

func counterSnapshot(t *testing.T, family string) map[string]float64 {
	t.Helper()
	fams, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	out := map[string]float64{}
	for _, f := range fams {
		if f.GetName() != family {
			continue
		}
		for _, m := range f.GetMetric() {
			kvs := make([]string, 0, len(m.GetLabel())*2)
			for _, l := range m.GetLabel() {
				kvs = append(kvs, l.GetName(), l.GetValue())
			}
			out[labelKeyOf(kvs...)] = m.GetCounter().GetValue()
		}
	}
	return out
}

func counterDelta(before, after map[string]float64, kvs ...string) float64 {
	k := labelKeyOf(kvs...)
	return after[k] - before[k]
}

func sumLabelCounterDelta(before, after map[string]float64, labelKey, labelVal string) float64 {
	needle := "\x00" + labelKey + "=" + labelVal + "\x00"
	keys := map[string]bool{}
	for k := range before {
		keys[k] = true
	}
	for k := range after {
		keys[k] = true
	}
	var sum float64
	for k := range keys {
		if strings.Contains("\x00"+k+"\x00", needle) {
			sum += after[k] - before[k]
		}
	}
	return sum
}
