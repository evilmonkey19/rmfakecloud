package app

import (
	"testing"
	"time"
)

func TestGenerateCode(t *testing.T) {
	u := NewCodeConnector()

	code, err := u.NewCode("test")

	if err != nil {
		t.Error(err)
	}

	uid, err := u.ConsumeCode(code)
	if err != nil {
		t.Error(err)
	}

	if uid != "test" {
		t.Fail()
	}

	if _, err := u.ConsumeCode(code); err == nil {
		t.Fatal("expected a consumed code to be rejected")
	}
}

func TestCodeValidity(t *testing.T) {
	u := NewCodeConnector()
	if got := u.CodeValidity(); got != DefaultCodeValidity {
		t.Fatalf("validity = %v, want %v", got, DefaultCodeValidity)
	}
}

func TestNewCodeReplacesPreviousCode(t *testing.T) {
	u := newCodeConnector(time.Minute)

	first, err := u.NewCode("alice")
	if err != nil {
		t.Fatal(err)
	}
	second, err := u.NewCode("alice")
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("expected a different code")
	}
	if _, err := u.ConsumeCode(first); err == nil {
		t.Fatal("expected the old code to be invalidated")
	}
	uid, err := u.ConsumeCode(second)
	if err != nil || uid != "alice" {
		t.Fatalf("consume second: uid=%q err=%v", uid, err)
	}
}

func TestCodeExpires(t *testing.T) {
	u := newCodeConnector(10 * time.Millisecond)

	code, err := u.NewCode("alice")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(40 * time.Millisecond)
	if _, err := u.ConsumeCode(code); err == nil {
		t.Fatal("expected an expired code to be rejected")
	}
}
