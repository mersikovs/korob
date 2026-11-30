package grpcserver

import (
	"context"

	"github.com/mersikovs/korob.git/internal/logger"
	models "github.com/mersikovs/korob.git/internal/model"
	pb "github.com/mersikovs/korob.git/internal/proto"
	"github.com/mersikovs/korob.git/internal/service"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	pb.UnimplementedMetricsServer
	service *service.MetricService
	logger  logger.Logger
}

func GrpcNew(s *service.MetricService, l logger.Logger) *Server {
	return &Server{service: s, logger: l}
}

func (s *Server) UpdateMetrics(ctx context.Context, req *pb.UpdateMetricsRequest) (*pb.UpdateMetricsResponse, error) {
	validReq := make([]models.Metrics, 0, len(req.GetMetrics()))

	for _, m := range req.GetMetrics() {
		if m.GetId() != "" {
			validReq = append(validReq, convertToDomain(m))
		}
	}

	if len(validReq) == 0 {
		return nil, status.Error(codes.InvalidArgument, "no valid metrics provided")
	}

	serviceErr := s.service.UpdateMetricsFromStruct(ctx, validReq)
	if serviceErr != nil {
		s.logger.Info(serviceErr.Error())
		return nil, status.Errorf(codes.InvalidArgument, "failed to update metrics: %v", serviceErr)
	}

	return &pb.UpdateMetricsResponse{}, nil
}

func convertToDomain(m *pb.Metric) models.Metrics {
	var mType string
	if m.GetType() == pb.Metric_GAUGE {
		mType = models.Gauge
	} else {
		mType = models.Counter
	}

	val := m.GetValue()
	delta := m.GetDelta()

	return models.Metrics{
		ID:    m.GetId(),
		MType: mType,
		Value: &val,
		Delta: &delta,
	}
}
