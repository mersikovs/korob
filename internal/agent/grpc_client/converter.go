package grpcclient

import (
	models "github.com/mersikovs/korob.git/internal/model"
	pb "github.com/mersikovs/korob.git/internal/proto"
)

func ConvertToProto(metrics map[string]models.Metrics) []*pb.Metric {
	pbMetrics := make([]*pb.Metric, 0, len(metrics))

	for _, m := range metrics {
		pMetric := &pb.Metric{
			Id: m.ID,
		}

		switch m.MType {
		case "gauge":
			pMetric.Type = pb.Metric_GAUGE
			if m.Value != nil {
				pMetric.Value = *m.Value
			}
		case "counter":
			pMetric.Type = pb.Metric_COUNTER
			if m.Delta != nil {
				pMetric.Delta = *m.Delta
			}
		}

		pbMetrics = append(pbMetrics, pMetric)
	}

	return pbMetrics
}
