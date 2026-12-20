package httpapi

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	pb "jobportal/api/v1"
)

func registerAnalysis(hr *gin.RouterGroup, client pb.AnalysesClient) {
	path := "/:id/applications/:application/analysis"
	ref := func(c *gin.Context) *pb.ApplicationRef {
		id := paramID(c, "id")
		if c.IsAborted() {
			return nil
		}
		a := paramID(c, "application")
		if c.IsAborted() {
			return nil
		}
		return &pb.ApplicationRef{JobId: id, Id: a}
	}
	hr.GET(path, func(c *gin.Context) {
		in := ref(c)
		if in == nil {
			return
		}
		out, err := client.GetAnalysis(c.Request.Context(), in)
		applicationJSON(c, 200, out, err)
	})
	hr.POST(path, func(c *gin.Context) {
		in := ref(c)
		if in == nil {
			return
		}
		stream, err := client.Analyze(c.Request.Context(), in)
		if err != nil {
			rpcError(c, err)
			return
		}
		first := true
		for {
			e, err := stream.Recv()
			if err != nil {
				if first {
					switch status.Code(err) {
					case codes.AlreadyExists:
						fail(c, 409, "ANALYSIS_RUNNING", "正在分析，请查询现有进度")
					case codes.FailedPrecondition:
						fail(c, 503, "MODEL_NOT_CONFIGURED", "尚未配置模型")
					default:
						applicationError(c, err)
					}
				} else {
					fmt.Fprint(c.Writer, "event: error\ndata: {\"state\":\"FAILED\",\"errorCode\":\"STREAM_INTERRUPTED\"}\n\n")
					c.Writer.Flush()
				}
				return
			}
			var data []byte
			switch e.Kind {
			case "progress":
				data = []byte(fmt.Sprintf(`{"stage":%q}`, e.Stage))
			case "result", "error":
				data, err = protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(e.Analysis)
			default:
				return
			}
			if err != nil {
				return
			}
			if first {
				c.Header("Content-Type", "text/event-stream; charset=utf-8")
				c.Header("X-Accel-Buffering", "no")
				first = false
			}
			if _, err = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", e.Kind, data); err != nil {
				return
			}
			c.Writer.Flush()
			if e.Kind != "progress" {
				return
			}
		}
	})
}
