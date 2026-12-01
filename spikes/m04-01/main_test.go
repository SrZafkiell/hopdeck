package main

import (
	"strings"
	"testing"
)

// The spike's output is meant for a public report, so nothing that identifies the
// target, the caller or the account may survive the redactor.
func TestRedactor(t *testing.T) {
	r := newRedactor(target{Instance: "i-1234567890abcdef0", Host: "db.example.internal", Profile: "example-admin"})
	r.add("someone@example.com-0a1b2c3d4e5f6a7b8")
	in := "Starting session with SessionId: someone@example.com-0a1b2c3d4e5f6a7b8\n" +
		"Port 51234 opened for sessionId someone@example.com-0a1b2c3d4e5f6a7b8 on i-1234567890abcdef0.\n" +
		"to db.example.internal:3306 as example-admin in account 123456789012, " +
		"\"other@example.org\" asked."
	out := r.clean(in)
	for _, leak := range []string{"someone", "0a1b2c3d4e5f6a7b8", "1234567890abcdef0", "db.example", "example-admin", "123456789012", "other@"} {
		if strings.Contains(out, leak) {
			t.Errorf("%q survived the redactor: %s", leak, out)
		}
	}
	// What is not identifying stays readable.
	for _, kept := range []string{"Starting session with SessionId", "Port 51234 opened", ":3306", "asked."} {
		if !strings.Contains(out, kept) {
			t.Errorf("%q was lost: %s", kept, out)
		}
	}
}
