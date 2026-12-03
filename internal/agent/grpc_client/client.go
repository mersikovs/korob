package grpcclient

import (
	"context"
	"fmt"
	"time"

	"github.com/mersikovs/korob.git/internal/agent/transport"
	pb "github.com/mersikovs/korob.git/internal/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const retryPolicy = `{
    "methodConfig": [{
        "name": [{"service": "metrics.Metrics"}],
        "retryPolicy": {
            "MaxAttempts": 3,
            "InitialBackoff": "0.1s",
            "MaxBackoff": "1s",
            "BackoffMultiplier": 2.0,
            "RetryableStatusCodes": ["UNAVAILABLE", "ABORTED"]
        }
    }]
}`

type Client struct {
	conn *grpc.ClientConn
	api  pb.MetricsClient
}

func GrpcNew(target string) (*Client, error) {
	conn, err := grpc.NewClient(
		target,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(retryPolicy),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create grpc client: %w", err)
	}

	return &Client{
		conn: conn,
		api:  pb.NewMetricsClient(conn),
	}, nil
}

func (c *Client) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

func (c *Client) UpdateMetrics(ctx context.Context, metrics []*pb.Metric) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	realIP, err := transport.DefaultLocalIP(ctx)
	if err != nil {
		return fmt.Errorf("failed to get local IP: %w", err)
	}

	md := metadata.Pairs("x-real-ip", realIP)
	ctx = metadata.NewOutgoingContext(ctx, md)

	_, err = c.api.UpdateMetrics(ctx, &pb.UpdateMetricsRequest{
		Metrics: metrics,
	})
	if err != nil {
		if st, ok := status.FromError(err); ok {
			return fmt.Errorf("grpc error [%s]: %s", st.Code(), st.Message())
		}
		return fmt.Errorf("failed to call UpdateMetrics: %w", err)
	}

	return nil
}
