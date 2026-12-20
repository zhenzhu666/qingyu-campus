//go:build integration

package applications

import (
	"context"
	"crypto/rand"
	"os"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
	pb "jobportal/api/v1"
	token "jobportal/internal/auth"
	"jobportal/logic-service/internal/auth"
	"jobportal/logic-service/internal/db"
	"jobportal/logic-service/internal/jobs"
)

func identity(t *testing.T, id uint64, role string) context.Context {
	t.Helper()
	key := []byte(rand.Text() + rand.Text())
	raw, err := token.Issue(key, id, role)
	if err != nil {
		t.Fatal(err)
	}
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+raw))
	var signed context.Context
	_, err = auth.Interceptor(key)(ctx, nil, &grpc.UnaryServerInfo{FullMethod: pb.Applications_Apply_FullMethodName}, func(c context.Context, _ any) (any, error) { signed = c; return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func TestConcurrentApplications(t *testing.T) {
	if os.Getenv("DB_ADDR") != "127.0.0.1:13307" || os.Getenv("DB_NAME") != "jobportal_test" {
		t.Fatal("requires isolated local DB")
	}
	sql, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	var name string
	if sql.Raw("SELECT DATABASE()").Scan(&name).Error != nil || name != "jobportal_test" {
		t.Fatal("wrong db")
	}
	must := func(r *gorm.DB) {
		t.Helper()
		if r.Error != nil {
			t.Fatal(r.Error)
		}
	}
	user := func(role string) uint64 {
		email := rand.Text() + "@example.invalid"
		must(sql.Exec("INSERT INTO users(email,password_hash,role) VALUES(?,'!',?)", email, role))
		var id uint64
		must(sql.Raw("SELECT id FROM users WHERE email=?", email).Scan(&id))
		return id
	}
	hrID, studentID := user(token.HR), user(token.Student)
	hr, student := identity(t, hrID, token.HR), identity(t, studentID, token.Student)
	must(sql.Exec(`INSERT INTO resumes(student_id,revision,confirmed_json,confirmed_key) VALUES(?,2,?,?)`, studentID, `{"fields":{"name":"Test","phone":"00000000000"},"filename":"sample.pdf"}`, "resumes/"+rand.Text()+".pdf"))
	catalogue := jobs.Service{DB: sql}
	service := Service{DB: sql}
	newJob := func() uint64 {
		j := jobs.Job{HRID: hrID, Title: "Race check", Status: "OPEN", City: "武汉", Description: "校招", Requirements: "Go"}
		must(sql.Create(&j))
		t.Cleanup(func() {
			if sql.Exec("UPDATE jobs SET status='CLOSED' WHERE id=? AND hr_id=?", j.ID, hrID).Error != nil {
				t.Error("closing fixture failed")
			}
		})
		return j.ID
	}
	count := func(job uint64) int64 {
		var n int64
		must(sql.Table("applications").Where("job_id=?", job).Count(&n))
		return n
	}
	apply := func(id uint64) codes.Code {
		_, err := service.Apply(student, &pb.ApplyRequest{JobId: id})
		return status.Code(err)
	}
	first := newJob()
	if _, err = service.Apply(hr, &pb.ApplyRequest{JobId: first}); status.Code(err) != codes.PermissionDenied {
		t.Fatal("HR must not apply")
	}
	start := make(chan struct{})
	results := make(chan codes.Code, 10)
	for range 10 {
		go func() { <-start; results <- apply(first) }()
	}
	close(start)
	tally := map[codes.Code]int{}
	for range 10 {
		tally[<-results]++
	}
	if tally[codes.OK] != 1 || tally[codes.AlreadyExists] != 9 || count(first) != 1 {
		t.Fatalf("unexpected results %v", tally)
	}
	if _, err = catalogue.DeleteJob(hr, &pb.JobID{Id: first}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("delete with history: %v", err)
	}
	t.Log("10 simultaneous requests: 1 accepted, 9 duplicates, 1 row")
	for range 10 {
		id := newJob()
		gate := make(chan struct{})
		del := make(chan codes.Code, 1)
		go func() { <-gate; _, err := catalogue.DeleteJob(hr, &pb.JobID{Id: id}); del <- status.Code(err) }()
		close(gate)
		a, d := apply(id), <-del
		var remaining int64
		must(sql.Table("jobs").Where("id=?", id).Count(&remaining))
		if (a == codes.OK && d == codes.FailedPrecondition && remaining == 1 && count(id) == 1) || (a == codes.NotFound && d == codes.OK && remaining == 0 && count(id) == 0) {
			continue
		}
		t.Fatalf("inconsistent apply/delete: %v %v", a, d)
	}
	t.Log("10 apply/delete races consistent")
}
