//go:build windows

package app

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestWindowsWindowFrameOptions(t *testing.T) {
	if !hasAppWindowControls() {
		t.Fatal("expected Windows to use client-drawn window controls")
	}
	for _, style := range []mygo.TitleBarStyle{mygo.TitleBarHidden, mygo.TitleBarHiddenInset} {
		got := applyWindowsFrameOptions(mygo.WindowOptions{TitleBarStyle: style})
		if !got.HideWindowButtons {
			t.Errorf("TitleBarStyle=%q: HideWindowButtons = false, want true", style)
		}
		if got.Frameless {
			t.Errorf("TitleBarStyle=%q: Frameless = true, want false to preserve native frame edges", style)
		}
	}
	def := applyWindowsFrameOptions(mygo.WindowOptions{TitleBarStyle: mygo.TitleBarDefault})
	if def.HideWindowButtons {
		t.Fatal("TitleBarDefault should not hide system window buttons")
	}
}
