package httpapi

import (
	"context"
	"strconv"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pb "jobportal/api/v1"
)

func job(j *pb.Job) gin.H {
	return gin.H{"id": strconv.FormatUint(j.Id, 10), "title": j.Title, "city": j.City, "status": j.Status,
		"applied": j.Applied, "applicationCount": j.ApplicationCount, "description": j.Description, "requirements": j.Requirements, "createdAt": j.CreatedAt, "updatedAt": j.UpdatedAt}
}

type listRPC func(context.Context, *pb.ListRequest, ...grpc.CallOption) (*pb.JobList, error)

func pagination(c *gin.Context) *pb.ListRequest {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, err2 := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	if err != nil || err2 != nil || page < 1 || page > 1000000 || size < 1 || size > 100 {
		fail(c, 400, "INVALID_PAGE", "分页参数无效")
		return nil
	}
	return &pb.ListRequest{Page: int32(page), PageSize: int32(size)}
}
func listJobs(call listRPC) gin.HandlerFunc {
	return func(c *gin.Context) {
		p := pagination(c)
		if p == nil {
			return
		}
		p.Q, p.City, p.Category = c.Query("q"), c.Query("city"), c.Query("category")
		p.Status, p.Sort = c.Query("status"), c.Query("sort")
		page, size := p.Page, p.PageSize
		out, err := call(c.Request.Context(), p)
		if err != nil {
			rpcError(c, err)
			return
		}
		items := make([]gin.H, 0, len(out.Items))
		for _, j := range out.Items {
			items = append(items, job(j))
		}
		c.JSON(200, gin.H{"items": items, "total": out.Total, "page": page, "pageSize": size,
			"cities": append([]string{}, out.Cities...), "stats": gin.H{"total": out.JobCount, "open": out.OpenCount, "received": out.Received, "pending": out.Pending}})
	}
}

type fields struct {
	Title        *string `json:"title"`
	City         *string `json:"city"`
	Description  *string `json:"description"`
	Requirements *string `json:"requirements"`
}

func create(client pb.JobsClient) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input fields
		if !decode(c, &input) {
			return
		}
		if input.Title == nil || input.City == nil || input.Description == nil || input.Requirements == nil {
			fail(c, 400, "MISSING_FIELD", "请填写全部岗位信息")
			return
		}
		out, err := client.CreateJob(c.Request.Context(), &pb.CreateJobRequest{Title: *input.Title, City: *input.City, Description: *input.Description, Requirements: *input.Requirements})
		if err != nil {
			rpcError(c, err)
			return
		}
		c.JSON(201, job(out))
	}
}
func byID(client pb.JobsClient) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.Param("id")
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			fail(c, 400, "INVALID_ID", "岗位编号无效")
			return
		}
		ctx := c.Request.Context()
		var out *pb.Job
		switch c.Request.Method {
		case "GET":
			out, err = client.GetOpenJob(ctx, &pb.JobID{Id: id})
		case "DELETE":
			if _, err := client.DeleteJob(ctx, &pb.JobID{Id: id}); err != nil {
				if status.Code(err) == codes.FailedPrecondition {
					fail(c, 409, "JOB_HAS_APPLICATIONS", "岗位已有投递记录，不能删除，可下架停止招聘")
					return
				}
				rpcError(c, err)
				return
			}
			c.Status(204)
			return
		case "PATCH":
			var input struct {
				fields
				Status *string `json:"status"`
			}
			if !decode(c, &input) {
				return
			}
			out, err = client.UpdateJob(ctx, &pb.UpdateJobRequest{Id: id, Title: input.Title, City: input.City, Description: input.Description, Requirements: input.Requirements, Status: input.Status})
		}
		if err != nil {
			rpcError(c, err)
			return
		}
		c.JSON(200, job(out))
	}
}
