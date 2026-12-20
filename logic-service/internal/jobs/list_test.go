//go:build integration

package jobs

import (
	"context"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	pb "jobportal/api/v1"
	token "jobportal/internal/auth"
	"jobportal/logic-service/internal/auth"
	"jobportal/logic-service/internal/db"
	"strings"
	"testing"
)

func TestOpenSeed(t *testing.T) {
	sql, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	var name string
	if err := sql.Raw("SELECT DATABASE()").Scan(&name).Error; err != nil || name != "jobportal_test" {
		t.Fatal("test database required")
	}
	s := Service{DB: sql}
	key := []byte(strings.Repeat("t", 32))
	info := &grpc.UnaryServerInfo{FullMethod: pb.Jobs_ListOpenJobs_FullMethodName}
	for role, want := range map[string]codes.Code{"": codes.Unauthenticated, "HR": codes.PermissionDenied, "STUDENT": codes.OK} {
		signed, _ := token.Issue(key, 42, role)
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+signed))
		result, err := auth.Interceptor(key)(ctx, nil, info, func(ctx context.Context, _ any) (any, error) {
			return s.ListOpenJobs(ctx, &pb.ListRequest{Page: 1, PageSize: 20})
		})
		if status.Code(err) != want {
			t.Fatalf("%q: %v", role, err)
		}
		if want == codes.OK {
			out := result.(*pb.JobList)
			// P4 creates short-lived open jobs concurrently in another package.
			var found int
			for _, j := range out.Items {
				if j.Status != "OPEN" {
					t.Fatal("hidden job returned")
				}
				if j.Title == "Go 后端开发实习生" {
					found++
				}
			}
			if found != 1 || out.Total < int64(len(out.Items)) {
				t.Fatal("missing or repeated open seed")
			}
		}
	}
}
