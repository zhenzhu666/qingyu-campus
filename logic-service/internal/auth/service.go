package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
	pb "jobportal/api/v1"
	token "jobportal/internal/auth"
)

type Service struct {
	pb.UnimplementedAuthServer
	DB  *gorm.DB
	Key []byte
}
type user struct {
	ID                        uint64
	Email, PasswordHash, Role string
}

func email(input string) string {
	v := strings.ToLower(strings.TrimSpace(input))
	if len(v) > 254 || v == "campus@example.invalid" || utf8.RuneCountInString(v) != len(v) {
		return ""
	}
	a, err := mail.ParseAddress(v)
	if err != nil || a.Address != v {
		return ""
	}
	return v
}

// Only accept the stored parameter profile. Never allocate based on database input.
const prefix = "$argon2id$v=19$m=19456,t=2,p=1$"

func derive(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 2, 19456, 1, 32)
}
func hash(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	enc := base64.RawStdEncoding.EncodeToString
	return prefix + enc(salt) + "$" + enc(derive(password, salt))
}
func matches(saved, password string) bool {
	raw, ok := strings.CutPrefix(saved, prefix)
	if !ok {
		return false
	}
	a, b, ok := strings.Cut(raw, "$")
	dec := base64.RawStdEncoding.DecodeString
	salt, e1 := dec(a)
	digest, e2 := dec(b)
	return ok && e1 == nil && e2 == nil && len(salt) == 16 && len(digest) == 32 && subtle.ConstantTimeCompare(digest, derive(password, salt)) == 1
}
func (s *Service) session(u user) (*pb.Session, error) {
	signed, err := token.Issue(s.Key, u.ID, u.Role)
	if err != nil {
		return nil, status.Error(codes.Internal, "signing failed")
	}
	return &pb.Session{Id: u.ID, Email: u.Email, Role: u.Role, Token: signed}, nil
}
func (s *Service) Register(ctx context.Context, in *pb.RegisterRequest) (*pb.Session, error) {
	u := user{Email: email(in.Email), Role: in.Role}
	n := utf8.RuneCountInString(in.Password)
	if u.Email == "" || n < 8 || n > 72 || strings.TrimSpace(in.Password) == "" || (in.Role != token.HR && in.Role != token.Student) {
		return nil, status.Error(codes.InvalidArgument, "invalid account")
	}
	u.PasswordHash = hash(in.Password)
	if err := s.DB.WithContext(ctx).Create(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, status.Error(codes.AlreadyExists, "email taken")
		}
		return nil, status.Error(codes.Unavailable, "database unavailable")
	}
	return s.session(u)
}
func (s *Service) Login(ctx context.Context, in *pb.LoginRequest) (*pb.Session, error) {
	denied := status.Error(codes.Unauthenticated, "invalid credentials")
	addr := email(in.Email)
	if addr == "" || utf8.RuneCountInString(in.Password) > 72 {
		return nil, denied
	}
	var u user
	err := s.DB.WithContext(ctx).Where("email = ?", addr).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, denied
	}
	if err != nil {
		return nil, status.Error(codes.Unavailable, "database unavailable")
	}
	if !matches(u.PasswordHash, in.Password) {
		return nil, denied
	}
	return s.session(u)
}
