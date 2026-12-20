package resume

import (
	pb "jobportal/api/v1"
	"testing"
)

func TestConfirmationRequiresNameAndContact(t *testing.T) {
	for _, tc := range []struct {
		v  *pb.ResumeFields
		ok bool
	}{
		{&pb.ResumeFields{}, false},
		{&pb.ResumeFields{Name: "小林"}, false},
		{&pb.ResumeFields{Name: " ", Phone: "00000000000"}, false},
		{&pb.ResumeFields{Name: "小林", Email: "bad"}, false},
		{&pb.ResumeFields{Name: "小林", Phone: "1-----2"}, false},
		{&pb.ResumeFields{Name: "小林", Email: "lin@example.org"}, true},
		{&pb.ResumeFields{Name: "小林", Phone: "00000000000"}, true},
	} {
		if valid(tc.v, true) != tc.ok {
			t.Error("unexpected confirmation result")
		}
	}
}
