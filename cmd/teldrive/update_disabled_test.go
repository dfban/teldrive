package main

import "testing"

func TestNoOfficialUpdateCommand(t *testing.T) {
	if _, _, err := newRootCommand().Find([]string{"update"}); err == nil {
		t.Fatal("official update command must stay disabled")
	}
}
