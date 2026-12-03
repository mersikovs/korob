package metric_sender

import (
	"context"

	grpcclient "github.com/mersikovs/korob.git/internal/agent/grpc_client"
	models "github.com/mersikovs/korob.git/internal/model"
)

type GRPCSender struct {
	client *grpcclient.Client
}

func NewGRPCSender(client *grpcclient.Client) *GRPCSender {
	return &GRPCSender{client: client}
}

func (s *GRPCSender) Send(ctx context.Context, metrics map[string]models.Metrics) error {
	if len(metrics) == 0 {
		return nil
	}

	pbMetrics := grpcclient.ConvertToProto(metrics)

	return s.client.UpdateMetrics(ctx, pbMetrics)
}
