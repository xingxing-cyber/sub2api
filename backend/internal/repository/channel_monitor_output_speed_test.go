package repository

import "testing"

func TestMonitorSpeedMergesHistogramsRatherThanChannelThroughput(t *testing.T) {
	a := newMetricAccumulator()
	if got := a.metric(1, false).OutputTPS; got != nil {
		t.Fatal("missing samples should not invent a speed")
	}
	a.addHistogram(channelMonitorV2Histogram{Metric: "output_tps", UpperBound: 30, Count: 1})
	a.addHistogram(channelMonitorV2Histogram{Metric: "output_tps", UpperBound: 60, Count: 3})
	a.output = 1000000
	if got := a.metric(60, false).OutputTPS; got == nil || *got != 60 {
		t.Fatalf("expected median 60, got %v", got)
	}
}
