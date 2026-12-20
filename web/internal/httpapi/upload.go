package httpapi

import (
	"context"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"encoding/json"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	pb "jobportal/api/v1"
)

func registerResumes(group *gin.RouterGroup, client pb.ResumesClient) {
	group.GET("", func(c *gin.Context) {
		reply, err := client.GetResume(c.Request.Context(), &pb.Empty{})
		resumeReply(c, reply, err)
	})
	group.PUT("/draft", func(c *gin.Context) {
		var in struct {
			Revision *uint64
			Fields   *pb.ResumeFields
		}
		if !decode(c, &in) {
			return
		}
		if in.Revision == nil || in.Fields == nil {
			fail(c, 400, "INVALID_DRAFT", "请提交版本号和简历字段")
			return
		}
		reply, err := client.SaveDraft(c.Request.Context(), &pb.DraftInput{Revision: *in.Revision, Fields: in.Fields})
		resumeReply(c, reply, err)
	})
	group.POST("/confirm", func(c *gin.Context) {
		var in struct{ Revision *uint64 }
		if !decode(c, &in) {
			return
		}
		if in.Revision == nil {
			fail(c, 400, "INVALID_REVISION", "缺少简历版本号")
			return
		}
		reply, err := client.ConfirmResume(c.Request.Context(), &pb.Revision{Revision: *in.Revision})
		resumeReply(c, reply, err)
	})
	group.POST("/upload", uploadResume(client))
	group.GET("/file", downloadResume(client))
}

func resumeError(c *gin.Context, err error) {
	switch status.Code(err) {
	case codes.Aborted:
		fail(c, 409, "STALE_REVISION", "简历已在其他页面更新，请重新加载后再操作")
	case codes.FailedPrecondition:
		fail(c, 409, "DRAFT_REQUIRED", "请先上传或保存草稿")
	case codes.NotFound:
		fail(c, 404, "NO_FILE", "暂无该版本的简历")
	case codes.Unimplemented:
		fail(c, 415, "INVALID_FILE", "仅支持完整、未加密的 PDF 或 DOCX 文件")
	case codes.ResourceExhausted:
		fail(c, 413, "FILE_TOO_LARGE", "简历不能超过 10 MB")
	case codes.InvalidArgument:
		if status.Convert(err).Message() == "invalid contact" {
			fail(c, 400, "INVALID_CONTACT", "请填写姓名，并提供有效的电话或邮箱，检查已填写的联系方式")
			return
		}
		fail(c, 400, "INVALID_RESUME", "请检查简历格式和字段长度")
	default:
		rpcError(c, err)
	}
}

func resumeReply(c *gin.Context, out *pb.DraftReply, err error) {
	if err != nil {
		resumeError(c, err)
		return
	}
	version := func(v *pb.ResumeVersion) json.RawMessage {
		if v == nil {
			return nil
		}
		data, _ := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(v)
		return data
	}
	c.JSON(http.StatusOK, gin.H{"revision": out.Revision, "draft": version(out.Draft), "confirmed": version(out.Confirmed)})
}

func uploadResume(client pb.ResumesClient) gin.HandlerFunc {
	return func(c *gin.Context) {
		invalid := func() { fail(c, 400, "INVALID_UPLOAD", "请依次提交版本号和一个非空文件") }
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 12<<20)
		parts, err := c.Request.MultipartReader()
		if err != nil {
			invalid()
			return
		}
		rev, err := parts.NextPart()
		if err != nil || rev.FormName() != "revision" || rev.FileName() != "" {
			invalid()
			return
		}
		raw, err := io.ReadAll(io.LimitReader(rev, 21))
		if err != nil || len(raw) > 20 {
			invalid()
			return
		}
		revision, err := strconv.ParseUint(string(raw), 10, 64)
		if err != nil {
			invalid()
			return
		}
		file, err := parts.NextPart()
		if err != nil || file.FormName() != "file" || file.FileName() == "" {
			invalid()
			return
		}
		name := file.FileName()
		ext := strings.ToLower(path.Ext(name))
		if (ext != ".pdf" && ext != ".docx") || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 240 || strings.ContainsAny(name, "/\\\x00\r\n") {
			fail(c, 415, "INVALID_FILE", "请选择 PDF 或 DOCX 文件，文件名最多 240 字")
			return
		}
		// Only close the send side after the last multipart boundary. Cancellation must not commit a prefix.
		ctx, cancel := context.WithCancel(c.Request.Context())
		defer cancel()
		stream, err := client.UploadResume(ctx)
		if err != nil {
			resumeError(c, err)
			return
		}
		send := func(frame *pb.UploadChunk) bool {
			err := stream.Send(frame)
			if err == io.EOF {
				_, err = stream.CloseAndRecv()
			}
			if err != nil {
				resumeError(c, err)
				return false
			}
			return true
		}
		if !send(&pb.UploadChunk{Meta: &pb.FileMeta{Filename: name, Format: ext[1:], Revision: revision}}) {
			return
		}
		total := 0
		for {
			buf := make([]byte, 64<<10)
			n, err := io.ReadFull(file, buf)
			total += n
			if total > 10<<20 {
				fail(c, 413, "FILE_TOO_LARGE", "简历不能超过 10 MB")
				return
			}
			if n > 0 && !send(&pb.UploadChunk{Data: buf[:n]}) {
				return
			}
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				break
			}
			if err != nil {
				invalid()
				return
			}
		}
		if _, err = parts.NextPart(); err != io.EOF || total == 0 {
			invalid()
			return
		}
		reply, err := stream.CloseAndRecv()
		resumeReply(c, reply, err)
	}
}

func downloadResume(client pb.ResumesClient) gin.HandlerFunc {
	return func(c *gin.Context) {
		rev, err := strconv.ParseUint(c.Query("revision"), 10, 64)
		v := c.Query("version")
		if err != nil || (v != "draft" && v != "confirmed") {
			fail(c, 400, "INVALID_VERSION", "请选择简历版本")
			return
		}
		stream, err := client.DownloadResume(c.Request.Context(), &pb.FileRequest{Revision: rev, Version: v})
		if err != nil {
			resumeError(c, err)
			return
		}
		streamFile(c, stream.Recv, resumeError)
	}
}
func streamFile(c *gin.Context, recv func() (*pb.FileChunk, error), onError func(*gin.Context, error)) {
	for {
		chunk, err := recv()
		if err == io.EOF {
			return
		}
		if err != nil {
			if !c.Writer.Written() {
				onError(c, err)
			}
			return
		}
		if !c.Writer.Written() {
			c.Header("Content-Length", strconv.FormatUint(uint64(chunk.TotalBytes), 10))
			c.Header("Content-Type", "application/octet-stream")
			c.Header("X-Content-Type-Options", "nosniff")
			c.Header("Content-Disposition", "attachment; filename=resume."+chunk.Format)
		}
		if _, err = c.Writer.Write(chunk.Data); err != nil {
			return
		}
	}
}
