package resume

import (
	"context"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"io"
	pb "jobportal/api/v1"
	"testing"
)

func TestFrames(t *testing.T) {
	meta := &pb.UploadChunk{Meta: &pb.FileMeta{Filename: "resume.pdf", Format: "pdf"}}
	for _, tc := range []struct {
		title string
		first *pb.UploadChunk
		size  int
		end   error
		want  codes.Code
	}{
		{"missing metadata", &pb.UploadChunk{Data: []byte{1}}, 1, io.EOF, codes.InvalidArgument},
		{"empty", meta, 0, io.EOF, codes.InvalidArgument},
		{"limit", meta, 10 << 20, io.EOF, codes.OK},
		{"over", meta, (10 << 20) + 1, io.EOF, codes.ResourceExhausted},
		{"interrupted", meta, 15, context.Canceled, codes.Canceled},
	} {
		t.Run(tc.title, func(t *testing.T) {
			first := true
			remaining := tc.size
			m, b, err := receive(func() (*pb.UploadChunk, error) {
				if first {
					first = false
					return tc.first, nil
				}
				if remaining == 0 {
					return nil, tc.end
				}
				n := min(remaining, 64<<10)
				remaining -= n
				return &pb.UploadChunk{Data: make([]byte, n)}, nil
			})
			if status.Code(err) != tc.want {
				t.Fatalf("got %v want %v", err, tc.want)
			}
			if err == nil && (m != meta.Meta || len(b) != tc.size) {
				t.Error("invalid assembled file")
			}
		})
	}
}
