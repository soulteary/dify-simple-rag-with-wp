package main

import "testing"

func TestRemoveImages(t *testing.T) {
	if got := RemoveImages("a![pic](p.png)[link](page)![img](i.jpg)b"); got != "a[link](page)b" {
		t.Fatalf("got %q", got)
	}
}
