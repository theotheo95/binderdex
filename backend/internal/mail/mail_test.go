package mail

import "testing"

func TestEnvelope(t *testing.T) {
	for in, want := range map[string]string{
		"BinderDex <no-reply@example.com>": "no-reply@example.com",
		"no-reply@example.com":             "no-reply@example.com",
	} {
		if got := envelope(in); got != want {
			t.Errorf("envelope(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSMTPRejectsHeaderInjection(t *testing.T) {
	err := SMTP{Addr: "127.0.0.1:1", From: "a@example.com"}.Send(t.Context(), "x@example.com\r\nBcc: y@example.com", "hi", "body")
	if err == nil {
		t.Fatal("want an error for a line break in the recipient")
	}
}
