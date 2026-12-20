package httpapi

import (
	"context"
	"crypto/rand"
	"io"
	"jobportal/internal/auth"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pb "jobportal/api/v1"
)

func New(conn *grpc.ClientConn, key []byte) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Header("X-Request-ID", rand.Text())
		c.Header("Cache-Control", "no-store")
		timeout := 6 * time.Second
		if strings.HasPrefix(c.Request.URL.Path, "/api/v1/me/resume/") || strings.HasSuffix(c.Request.URL.Path, "/file") || strings.HasSuffix(c.Request.URL.Path, "/analysis") {
			timeout = 60 * time.Second
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}, gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, _ any) { fail(c, 500, "INTERNAL", "服务异常") }))
	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	api := r.Group("/api/v1")
	jc := pb.NewJobsClient(conn)
	ac := pb.NewAuthClient(conn)
	api.POST("/auth/register", account(ac, true))
	api.POST("/auth/login", account(ac, false))
	registerResumes(api.Group("/me/resume", gate(key, auth.Student)), pb.NewResumesClient(conn))
	student := api.Group("/jobs", gate(key, auth.Student))
	student.GET("", listJobs(jc.ListOpenJobs))
	student.GET("/:id", byID(jc))
	hr := api.Group("/hr/jobs", gate(key, auth.HR))
	hr.GET("", listJobs(jc.ListMyJobs))
	hr.POST("", create(jc))
	hr.PATCH("/:id", byID(jc))
	hr.DELETE("/:id", byID(jc))
	registerApplications(api, student, hr, key, pb.NewApplicationsClient(conn))
	registerAnalysis(hr, pb.NewAnalysesClient(conn))
	return r
}

func fail(c *gin.Context, httpCode int, code, message string) {
	c.AbortWithStatusJSON(httpCode, gin.H{"code": code, "message": message, "requestId": c.Writer.Header().Get("X-Request-ID")})
}
func rpcError(c *gin.Context, err error) {
	switch status.Code(err) {
	case codes.InvalidArgument:
		fail(c, 400, "INVALID_ARGUMENT", "请检查输入的内容和长度")
	case codes.Unauthenticated:
		fail(c, 401, "UNAUTHENTICATED", "登录信息无效，请重新登录")
	case codes.PermissionDenied:
		fail(c, 403, "FORBIDDEN", "当前身份无权执行此操作")
	case codes.NotFound:
		fail(c, 404, "NOT_FOUND", "岗位不存在或已下架")
	case codes.AlreadyExists:
		fail(c, 409, "EMAIL_TAKEN", "该邮箱已注册")
	case codes.FailedPrecondition:
		fail(c, 409, "CONFLICT", "岗位状态已变化，请刷新后重试")
	case codes.Unavailable, codes.DeadlineExceeded:
		fail(c, 503, "UNAVAILABLE", "服务暂时不可用，请稍后重试")
	default:
		fail(c, 500, "INTERNAL", "服务异常")
	}
}
