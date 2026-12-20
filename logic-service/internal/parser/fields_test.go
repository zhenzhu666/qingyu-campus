package parser

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTemplates(t *testing.T) {
	for _, template := range []string{"resume", "resume-alt"} {
		dir := filepath.Join("..", "..", "..", "scripts", "fixtures", template)
		var want Fields
		data, err := os.ReadFile(dir + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &want); err != nil {
			t.Fatal(err)
		}
		for _, ext := range []string{"docx", "pdf"} {
			t.Run(template+"."+ext, func(t *testing.T) {
				f, err := os.Open(dir + "." + ext)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				txt, err := Extract(context.Background(), ext, f)
				if err != nil {
					t.Fatal(err)
				}
				got, _ := ParseFields(txt)
				if !reflect.DeepEqual(want, got) {
					t.Errorf("got %+v, want %+v", got, want)
				}
			})
		}
	}
}
func TestNoText(t *testing.T) {
	f, err := os.Open("../../../scripts/fixtures/scan.pdf")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	text, err := Extract(context.Background(), "pdf", f)
	if err != nil || text != "" {
		t.Fatal("expected valid PDF without text")
	}
	got, warnings := ParseFields(text)
	if got != (Fields{}) || len(warnings) == 0 {
		t.Fatal("scan should request manual input")
	}
}
func TestNoInvention(t *testing.T) {
	got, _ := ParseFields("个人简历\n教育背景\n2022-2026 硕士\n技能\nPython")
	if got.Name != "" || got.Phone != "" || got.Email != "" || got.School != "" || got.Skills != "Python" {
		t.Fatalf("unexpected: %+v", got)
	}
}
