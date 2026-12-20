package jobs

import (
	pb "jobportal/api/v1"
	"testing"
)

func ptr(s string) *string { return &s }
func TestTransitions(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		ok       bool
	}{
		{"DRAFT", "OPEN", true}, {"OPEN", "CLOSED", true}, {"CLOSED", "OPEN", true}, {"DRAFT", "CLOSED", false}, {"OPEN", "DRAFT", false}, {"OPEN", "deleted", false},
	} {
		job := Job{Title: "测试", City: "武汉", Description: "职责", Requirements: "要求", Status: tc.from}
		err := applyPatch(&job, &pb.UpdateJobRequest{Status: &tc.to})
		if (err == nil) != tc.ok || tc.ok && job.Status != tc.to {
			t.Error(tc.from, tc.to, err)
		}
	}
	if applyPatch(&Job{}, &pb.UpdateJobRequest{Title: ptr(" ")}) == nil {
		t.Fatal("blank title")
	}
}
