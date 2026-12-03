package metric_sender

import (
	"context"

	models "github.com/mersikovs/korob.git/internal/model"
)

type MetricSender interface {
	Send(ctx context.Context, metrics map[string]models.Metrics) error
}
