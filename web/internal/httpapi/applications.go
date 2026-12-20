package httpapi

import (
	"encoding/json"
	"strconv"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "jobportal/api/v1"
	"jobportal/internal/auth"
)

func applicationError(c *gin.Context, err error) {
	switch status.Code(err) {
	case codes.NotFound:
		fail(c, 404, "NOT_FOUND", "岗位或投递记录不存在")
	case codes.AlreadyExists:
		fail(c, 409, "ALREADY_APPLIED", "你已投递该岗位，请查看我的投递")
	case codes.FailedPrecondition:
		if status.Convert(err).Message() == "confirm resume" {
			fail(c, 409, "RESUME_REQUIRED", "请先确认一份正式简历")
			return
		}
		fail(c, 409, "JOB_CLOSED", "岗位已停止招聘")
	case codes.Aborted:
		fail(c, 409, "STALE_REVISION", "简历已更新，请重新核对正式版")
	default:
		rpcError(c, err)
	}
}

func paramID(c *gin.Context, key string) uint64 {
	value, err := strconv.ParseUint(c.Param(key), 10, 64)
	if err != nil || value == 0 {
		fail(c, 400, "INVALID_ID", "岗位或投递编号无效")
		return 0
	}
	return value
}

func applicationJSON(c *gin.Context, code int, out proto.Message, err error) {
	if err != nil {
		applicationError(c, err)
		return
	}
	b, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(out)
	if err != nil {
		rpcError(c, err)
		return
	}
	c.Data(code, "application/json; charset=utf-8", b)
}

func registerApplications(api, student, hr *gin.RouterGroup, key []byte, client pb.ApplicationsClient) {
	student.POST("/:id/applications", func(c *gin.Context) {
		jobID := paramID(c, "id")
		if c.IsAborted() {
			return
		}
		var body struct {
			Revision *uint64 `json:"revision"`
		}
		if c.Request.ContentLength != 0 && !decode(c, &body) {
			return
		}
		out, err := client.Apply(c.Request.Context(), &pb.ApplyRequest{JobId: jobID, Revision: body.Revision})
		applicationJSON(c, 201, out, err)
	})
	mine := api.Group("/me/applications", gate(key, auth.Student))
	mine.GET("", applicationList(client, false))
	mine.GET("/:application", func(c *gin.Context) {
		id := paramID(c, "application")
		if c.IsAborted() {
			return
		}
		out, err := client.GetMyApplication(c.Request.Context(), &pb.ApplicationID{Id: id})
		applicationJSON(c, 200, out, err)
	})
	api.GET("/hr/applications", gate(key, auth.HR), applicationList(client, true))
	inbox := hr.Group("/:id/applications")
	inbox.GET("", applicationList(client, true))
	item := inbox.Group("/:application", func(c *gin.Context) {
		ref := &pb.ApplicationRef{JobId: paramID(c, "id")}
		if c.IsAborted() {
			return
		}
		ref.Id = paramID(c, "application")
		if c.IsAborted() {
			return
		}
		c.Set("applicationRef", ref)
	})
	item.GET("", func(c *gin.Context) {
		out, err := client.GetApplication(c.Request.Context(), c.MustGet("applicationRef").(*pb.ApplicationRef))
		applicationJSON(c, 200, out, err)
	})
	item.GET("/file", func(c *gin.Context) {
		stream, err := client.DownloadApplication(c.Request.Context(), c.MustGet("applicationRef").(*pb.ApplicationRef))
		if err != nil {
			applicationError(c, err)
			return
		}
		streamFile(c, stream.Recv, applicationError)
	})
}

func applicationList(client pb.ApplicationsClient, hr bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		paging := pagination(c)
		if paging == nil {
			return
		}
		var out *pb.ApplicationList
		var err error
		if hr {
			paging.Q, paging.Status = c.Query("q"), c.Query("status")
			req := &pb.ApplicationsRequest{Paging: paging, AllJobs: c.Param("id") == ""}
			if !req.AllJobs {
				req.JobId = paramID(c, "id")
				if c.IsAborted() {
					return
				}
			}
			out, err = client.ListApplications(c.Request.Context(), req)
		} else {
			out, err = client.ListMyApplications(c.Request.Context(), paging)
		}
		if err != nil {
			applicationError(c, err)
			return
		}
		items := make([]json.RawMessage, 0, len(out.Items))
		for _, item := range out.Items {
			b, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(item)
			if err != nil {
				rpcError(c, err)
				return
			}
			items = append(items, b)
		}
		c.JSON(200, gin.H{"page": paging.Page, "pageSize": paging.PageSize, "items": items, "total": out.Total, "jobTitle": out.JobTitle, "viewed": out.Viewed})
	}
}
