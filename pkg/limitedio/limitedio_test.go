package limitedio

import (
	"bytes"
	"strings"
	"testing"
)

func TestReadAllLimited(t *testing.T) {
	got, err := ReadAllLimited(strings.NewReader("1234"), 4)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "1234" {
		t.Fatalf("got %q", got)
	}
	if _, err := ReadAllLimited(strings.NewReader("12345"), 4); err == nil {
		t.Fatal("expected overflow error")
	}
}

func TestCopyLimited(t *testing.T) {
	var out bytes.Buffer
	written, err := CopyLimited(&out, strings.NewReader("1234"), 4)
	if err != nil {
		t.Fatal(err)
	}
	if written != 4 || out.String() != "1234" {
		t.Fatalf("written=%d output=%q", written, out.String())
	}
	if _, err := CopyLimited(&out, strings.NewReader("12345"), 4); err == nil {
		t.Fatal("expected overflow error")
	}
}
