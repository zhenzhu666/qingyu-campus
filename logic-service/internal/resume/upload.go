package resume

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"io"
	pb "jobportal/api/v1"
	token "jobportal/internal/auth"
	"jobportal/logic-service/internal/auth"
	"jobportal/logic-service/internal/parser"
	"jobportal/logic-service/internal/storage"
	"log"
	"path"
	"strings"
	"unicode/utf8"
)

const limit = 10 << 20

func receive(recv func() (*pb.UploadChunk, error)) (*pb.FileMeta, []byte, error) {
	first, err := recv()
	if err != nil || first.Meta == nil || len(first.Data) > 0 {
		return nil, nil, status.Error(codes.InvalidArgument, "missing metadata")
	}
	m := first.Meta
	if (m.Format != "pdf" && m.Format != "docx") || strings.ToLower(path.Ext(m.Filename)) != "."+m.Format || utf8.RuneCountInString(m.Filename) > 240 || strings.ContainsAny(m.Filename, "/\\\x00\r\n") {
		return nil, nil, status.Error(codes.Unimplemented, "unsupported file")
	}
	var buf bytes.Buffer
	for {
		item, err := recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, status.Error(codes.Canceled, "upload interrupted")
		}
		if item.Meta != nil || len(item.Data) == 0 || len(item.Data) > 64<<10 {
			return nil, nil, status.Error(codes.InvalidArgument, "invalid frame")
		}
		if buf.Len()+len(item.Data) > limit {
			return nil, nil, status.Error(codes.ResourceExhausted, "file too large")
		}
		buf.Write(item.Data)
	}
	if buf.Len() == 0 {
		return nil, nil, status.Error(codes.InvalidArgument, "empty file")
	}
	return m, buf.Bytes(), nil
}

func (s *Service) UploadResume(stream grpc.ClientStreamingServer[pb.UploadChunk, pb.DraftReply]) error {
	ctx := stream.Context()
	who, err := auth.Actor(ctx, token.Student)
	if err != nil {
		return err
	}
	meta, data, err := receive(stream.Recv)
	if err != nil {
		return err
	}
	result, err := s.upload(ctx, who.ID, meta, data)
	if err != nil {
		return err
	}
	return stream.SendAndClose(result)
}
func (s *Service) upload(ctx context.Context, id uint64, meta *pb.FileMeta, data []byte) (*pb.DraftReply, error) {
	r, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.Revision != meta.Revision {
		return nil, conflict
	}
	plain, err := parser.Extract(ctx, meta.Format, bytes.NewReader(data))
	if err != nil {
		return nil, status.Error(codes.Unimplemented, "invalid file")
	}
	values, notes := parser.ParseFields(plain)
	key := "resumes/" + rand.Text() + "." + meta.Format
	if err := ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	if err := s.Store.Put(ctx, key, data); err != nil {
		return nil, status.Error(codes.Unavailable, "storage unavailable")
	}
	r.DraftKey = key
	r.DraftJSON = encode(&pb.ResumeVersion{Fields: fields(&values), Filename: meta.Filename, Warnings: notes})
	result, err := s.save(ctx, r)
	if err != nil {
		fingerprint := sha256.Sum256([]byte(key))
		log.Printf("resume metadata write not confirmed, object fingerprint %x", fingerprint[:8])
	}
	return result, err
}

func (s *Service) DownloadResume(in *pb.FileRequest, stream grpc.ServerStreamingServer[pb.FileChunk]) error {
	ctx := stream.Context()
	who, err := auth.Actor(ctx, token.Student)
	if err != nil {
		return err
	}
	r, err := s.get(ctx, who.ID)
	if err != nil {
		return err
	}
	if r.Revision != in.Revision {
		return conflict
	}
	var key string
	switch in.Version {
	case "draft":
		key = r.DraftKey
	case "confirmed":
		key = r.ConfirmedKey
	default:
		return status.Error(codes.InvalidArgument, "invalid version")
	}
	if key == "" {
		return status.Error(codes.NotFound, "no file")
	}
	return SendOriginal(s.Store, key, stream)
}

// SendOriginal requires a key resolved from an authorized record, never client input.
func SendOriginal(store storage.Store, key string, stream grpc.ServerStreamingServer[pb.FileChunk]) error {
	data, err := store.Get(stream.Context(), key)
	if err != nil {
		return status.Error(codes.Unavailable, "storage unavailable")
	}
	ext := strings.TrimPrefix(path.Ext(key), ".")
	total := uint32(len(data))
	for len(data) > 0 {
		n := min(len(data), 64<<10)
		if err := stream.Send(&pb.FileChunk{Data: data[:n], Format: ext, TotalBytes: total}); err != nil {
			return err
		}
		data = data[n:]
	}
	return nil
}
