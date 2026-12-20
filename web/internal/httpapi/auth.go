package httpapi

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"io"
	pb "jobportal/api/v1"
	"jobportal/internal/auth"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

func decode(c *gin.Context, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
		fail(c, 400, "BAD_JSON", "请求格式或字段有误")
		return false
	}
	return true
}
func gate(key []byte, role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.GetHeader("Authorization")
		who, err := auth.Bearer(key, raw)
		if err != nil {
			fail(c, 401, "UNAUTHENTICATED", "请重新登录")
			return
		}
		if who.Role != role {
			fail(c, 403, "FORBIDDEN", "当前身份无权操作")
			return
		}
		c.Request = c.Request.WithContext(metadata.AppendToOutgoingContext(c.Request.Context(), "authorization", raw))
		c.Next()
	}
}
func account(client pb.AuthClient, register bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input struct{ Email, Password, Role string }
		if !decode(c, &input) {
			return
		}
		size := utf8.RuneCountInString(input.Password)
		if strings.TrimSpace(input.Email) == "" || size < 1 || size > 72 || register && (size < 8 || input.Role != auth.HR && input.Role != auth.Student) {
			fail(c, 400, "INVALID_ACCOUNT", "请检查邮箱、密码长度和身份")
			return
		}
		var result *pb.Session
		var err error
		ctx := c.Request.Context()
		code := 200
		if register {
			code = 201
			result, err = client.Register(ctx, &pb.RegisterRequest{Email: input.Email, Password: input.Password, Role: input.Role})
		} else {
			result, err = client.Login(ctx, &pb.LoginRequest{Email: input.Email, Password: input.Password})
		}
		if status.Code(err) == codes.Unauthenticated {
			fail(c, 401, "LOGIN_FAILED", "邮箱或密码不正确")
			return
		}
		if err != nil {
			rpcError(c, err)
			return
		}
		c.JSON(code, gin.H{"token": result.Token, "user": gin.H{"id": strconv.FormatUint(result.Id, 10), "email": result.Email, "role": result.Role}})
	}
}
