package client

import (
	"net"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"

	ierrors "github.com/kubewharf/kubebrain-client/errors"
)

// startMember serves health the way a KubeBrain client port does: the unnamed
// service is SERVING on every member, the leader service only on the leader.
func startMember(t *testing.T, leader bool) (string, *health.Server) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	h := health.NewServer()
	h.SetServingStatus("", grpc_health_v1.HealthCheckResponse_SERVING)
	setLeader(h, leader)
	s := grpc.NewServer()
	grpc_health_v1.RegisterHealthServer(s, h)
	go func() { _ = s.Serve(listener) }()
	t.Cleanup(s.Stop)
	return "http://" + listener.Addr().String(), h
}

func setLeader(h *health.Server, leader bool) {
	status := grpc_health_v1.HealthCheckResponse_NOT_SERVING
	if leader {
		status = grpc_health_v1.HealthCheckResponse_SERVING
	}
	h.SetServingStatus(leaderHealthService, status)
}

func TestCheckLeaderPicksOnlyTheLeader(t *testing.T) {
	a, _ := startMember(t, false)
	b, bHealth := startMember(t, true)
	c, cHealth := startMember(t, false)
	config := Config{Endpoints: []string{a, b, c}}
	checker := newLeaderChecker(config, []grpc.DialOption{grpc.WithInsecure()})

	for i := 0; i < 20; i++ {
		addr, err := checker.checkLeader()
		require.NoError(t, err)
		require.Equal(t, b, addr.Addr)
	}

	setLeader(bHealth, false)
	_, err := checker.checkLeader()
	require.Equal(t, ierrors.ErrNoLeader, err)

	setLeader(cHealth, true)
	addr, err := checker.checkLeader()
	require.NoError(t, err)
	require.Equal(t, c, addr.Addr)
}
