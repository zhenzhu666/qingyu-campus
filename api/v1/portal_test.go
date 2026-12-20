package portalv1

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

type testServer struct{ UnimplementedPortalServer }

func (testServer) Check(context.Context, *CheckRequest) (*CheckResponse, error) {
	return &CheckResponse{Status: "SERVING"}, nil
}

func TestCheckRoundTrip(t *testing.T) {
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	RegisterPortalServer(server, testServer{})
	go server.Serve(listener)
	defer server.Stop()
	conn, err := grpc.NewClient("passthrough:///local", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := NewPortalClient(conn).Check(ctx, &CheckRequest{})
	if err != nil || res.GetStatus() != "SERVING" {
		t.Fatalf("response %v, err %v", res, err)
	}
}
