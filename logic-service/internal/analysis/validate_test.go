package analysis

import (
	"encoding/json"
	pb "jobportal/api/v1"
	"strings"
	"testing"
)

func TestResult(t *testing.T) {
	good := `{"score":0,"highlights":[],"gaps":[],"questions":["如何测试？"]}`
	for _, bad := range []string{"wrong", strings.Replace(good, `"score":0,`, "", 1), strings.Replace(good, "0", "101", 1), strings.Replace(good, "0", "1.1", 1), strings.Replace(good, "[]", "null", 1), strings.Replace(good, "如何测试？", " ", 1), strings.Replace(good, `["如何测试？"]`, "[]", 1), good + good, strings.Replace(good, `"score":0`, `"score":null`, 1)} {
		if _, err := Validate(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	if out, err := Validate(good); err != nil || out.Score != 0 {
		t.Fatal("zero is valid")
	}
}
func TestPrivacy(t *testing.T) {
	d := &pb.ApplicationDetail{Job: &pb.Job{Requirements: "Go hr@example.org"}, Resume: &pb.ResumeVersion{Filename: "private.pdf", Fields: &pb.ResumeFields{Name: "林小禾", School: "海桥大学", Skills: "林小禾 Go 139-1111-2222", Projects: "事务 https://test.invalid/a 11010120000101001X", Education: "邮箱 test@a.io"}}}
	b, _ := json.Marshal(sanitized(d))
	for _, s := range []string{"林小禾", "海桥大学", "private", "139", "@", "110101", "https"} {
		if strings.Contains(string(b), s) {
			t.Fatal("leak", s)
		}
	}
	if !strings.Contains(string(b), "事务") {
		t.Fatal("lost project")
	}
}
