package main

import (
	"slices"
	"testing"
)

func TestMapBakeArgs(t *testing.T) {
	got := mapBakeArgs("/repo/Knight-Client", "/tmp/s.json", "/tmp/c.json")
	want := []string{
		"--headless",
		"--path", "/repo/Knight-Client",
		roomLayoutBakeScene,
		"--",
		"--out-server=/tmp/s.json",
		"--out-client=/tmp/c.json",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("mapBakeArgs = %v, want %v", got, want)
	}
}

func TestFirstDiffLine(t *testing.T) {
	if line, _, _ := firstDiffLine([]byte("a\nb\n"), []byte("a\nb\n")); line != 0 {
		t.Fatalf("identical inputs returned line %d", line)
	}
	line, a, b := firstDiffLine([]byte("line1\nfoo\nline3"), []byte("line1\nbar\nline3"))
	if line != 2 || a != "foo" || b != "bar" {
		t.Fatalf("got (%d, %q, %q), want (2, foo, bar)", line, a, b)
	}
	if line, _, _ := firstDiffLine([]byte("a\n"), []byte("a\r\n")); line != 1 {
		t.Fatalf("CRLF diff returned line %d, want 1", line)
	}
}

func TestBakeOutputsUnchanged(t *testing.T) {
	a := []byte(`{"layout_hash":"sha256:aaa"}`)
	b := []byte(`{"layout_hash":"sha256:bbb"}`)

	if !bakeOutputsUnchanged(a, a, a, a) {
		t.Fatal("expected true when both server and client outputs are unchanged")
	}
	if bakeOutputsUnchanged(a, b, a, a) {
		t.Fatal("expected false when client output changed even if server output stayed identical")
	}
	if bakeOutputsUnchanged(b, a, a, a) {
		t.Fatal("expected false when server output changed even if client output stayed identical")
	}
	if bakeOutputsUnchanged(b, b, a, a) {
		t.Fatal("expected false when both outputs changed")
	}
}

func TestMapBakeToolRegistered(t *testing.T) {
	if _, ok := findTool("map_bake"); !ok {
		t.Fatal("map_bake tool not registered")
	}
}
