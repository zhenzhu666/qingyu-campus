package auth

import (
	"context"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	token "jobportal/internal/auth"
	"testing"
)

type testStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s testStream) Context() context.Context { return s.ctx }

func TestStreamIdentity(t *testing.T) {
	key := []byte("unit-test-stream-authentication-key")
	for _, tc := range []struct {
		role string
		code codes.Code
	}{{"", codes.Unauthenticated}, {token.HR, codes.PermissionDenied}, {token.Student, codes.OK}} {
		ctx := context.Background()
		if tc.role != "" {
			jwt, err := token.Issue(key, 42, tc.role)
			if err != nil {
				t.Fatal(err)
			}
			ctx = metadata.NewIncomingContext(ctx, metadata.Pairs("authorization", "Bearer "+jwt))
		}
		err := StreamInterceptor(key)(nil, testStream{ctx: ctx}, nil, func(_ any, stream grpc.ServerStream) error {
			who, err := Actor(stream.Context(), token.Student)
			if err == nil && who.ID != 42 {
				t.Error("student id changed")
			}
			return err
		})
		if status.Code(err) != tc.code {
			t.Errorf("got %v want %v", status.Code(err), tc.code)
		}
	}
}
