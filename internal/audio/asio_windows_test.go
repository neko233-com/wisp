//go:build windows

package audio

import (
	"strings"
	"testing"
)

func TestASIOLoadRejectsANonDriverDLL(t *testing.T) {
	// The loader has to tell "a DLL" from "an ASIO driver". kernel32 is always
	// present and exports no ASIOInit, so it is the honest negative case; a
	// machine with no driver at all would skip this path entirely.
	_, err := loadASIOLibrary("kernel32.dll")
	if err == nil {
		t.Fatal("kernel32.dll was accepted as an ASIO driver")
	}
	if !strings.Contains(err.Error(), "ASIOInit") {
		t.Fatalf("the error does not say what was missing: %v", err)
	}
}

func TestASIOLoadRejectsAMissingFile(t *testing.T) {
	if _, err := loadASIOLibrary(`C:\does\not\exist\asio.dll`); err == nil {
		t.Fatal("a missing DLL was accepted")
	}
}

func TestASIOUnknownCLSIDResolvesToNothing(t *testing.T) {
	if got := asioDLLForCLSID("{00000000-0000-0000-0000-000000000000}"); got != "" {
		t.Fatalf("an unregistered CLSID resolved to %q", got)
	}
}

func TestListASIODriversSurvivesAnEmptyRegistry(t *testing.T) {
	// An empty list is the normal answer on a machine without a driver; the
	// selector must treat it as "skip ASIO", never as an error.
	got := ListASIODrivers()
	for _, d := range got {
		if d.DLL == "" || d.Name == "" {
			t.Fatalf("driver entry without a DLL or name: %+v", d)
		}
	}
	t.Logf("registered ASIO drivers: %d", len(got))
}

func TestOpenASIOWithoutADriverSaysSo(t *testing.T) {
	if len(ListASIODrivers()) > 0 {
		t.Skip("this machine has a driver; the negative path is not reachable")
	}
	_, err := openASIOSession("", 48000, 2, 0)
	if err == nil {
		t.Fatal("a session opened with no driver installed")
	}
	if !strings.Contains(err.Error(), "no ASIO driver") {
		t.Fatalf("unhelpful error: %v", err)
	}
}
