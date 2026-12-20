package analysis

import (
	"encoding/json"
	pb "jobportal/api/v1"
	"jobportal/logic-service/internal/model"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Result struct {
	Score      int32    `json:"score"`
	Highlights []string `json:"highlights"`
	Gaps       []string `json:"gaps"`
	Questions  []string `json:"questions"`
}

func Validate(text string) (*Result, error) {
	var data struct {
		Score      *int32   `json:"score"`
		Highlights []string `json:"highlights"`
		Gaps       []string `json:"gaps"`
		Questions  []string `json:"questions"`
	}
	if !json.Valid([]byte(text)) {
		return nil, model.ErrFormat
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if dec.Decode(&data) != nil || data.Score == nil || *data.Score < 0 || *data.Score > 100 || len(data.Questions) == 0 {
		return nil, model.ErrFormat
	}
	for _, list := range [][]string{data.Highlights, data.Gaps, data.Questions} {
		if list == nil || len(list) > 10 {
			return nil, model.ErrFormat
		}
		for i, s := range list {
			s = strings.TrimSpace(s)
			if s == "" || utf8.RuneCountInString(s) > 500 {
				return nil, model.ErrFormat
			}
			list[i] = s
		}
	}
	return &Result{*data.Score, data.Highlights, data.Gaps, data.Questions}, nil
}

var private = regexp.MustCompile(`(?i)(?:https?://|www\.)[^\s，。；]+|[\w.+%-]+@[\w.-]+|(?:\+?[0-9][\s()－-]*){7,20}[xX]?|(?:微信|学号|证件号|姓名|电话|住址|身份证)[：:\s]*[^\s，。；]+`)

func sanitized(d *pb.ApplicationDetail) model.Input {
	f := d.Resume.Fields
	clean := func(s string) string {
		for _, v := range []string{f.Email, f.Phone, f.Name} {
			if strings.TrimSpace(v) != "" {
				s = strings.ReplaceAll(s, strings.TrimSpace(v), "[已隐藏]")
			}
		}
		return private.ReplaceAllString(s, "[已隐藏]")
	}
	return model.Input{Requirements: clean(d.Job.Requirements), Education: clean(f.Education), Skills: clean(f.Skills), Projects: clean(f.Projects)}
}
