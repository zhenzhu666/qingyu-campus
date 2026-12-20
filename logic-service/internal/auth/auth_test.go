package auth

import "testing"

func TestPassword(t *testing.T) {
	a, b := hash("pass-示例-123"), hash("pass-示例-123")
	if a == b || !matches(a, "pass-示例-123") || matches(a, "wrong") || matches("!", "any") {
		t.Fatal("password check failed")
	}
}
func TestEmail(t *testing.T) {
	if email("  Tester@Example.Org ") != "tester@example.org" {
		t.Fatal("normalization failed")
	}
	for _, v := range []string{"a", "a@", "a b@example.org", "A <a@example.org>", "campus@example.invalid"} {
		if email(v) != "" {
			t.Error("accepted", v)
		}
	}
}
