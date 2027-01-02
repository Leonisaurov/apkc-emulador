package main

import (
	"os"
	"strings"
	"testing"
)

func consoleTexts(s *sesionPreview) []string {
	out := make([]string, 0, len(s.res.Consola))
	for _, line := range s.res.Consola {
		out = append(out, line.Texto)
	}
	return out
}

func hasConsoleText(s *sesionPreview, want string) bool {
	for _, got := range consoleTexts(s) {
		if strings.Contains(got, want) {
			return true
		}
	}
	return false
}

func consoleIndex(s *sesionPreview, want string) int {
	for i, got := range consoleTexts(s) {
		if strings.Contains(got, want) {
			return i
		}
	}
	return -1
}

func TestTareasVirtualesPendientesDesdeAPKFirmada(t *testing.T) {
	path := os.Getenv("APKC_TASK_SNAPSHOT_APK")
	if path == "" {
		t.Skip("set APKC_TASK_SNAPSHOT_APK to the signed first-party task snapshot fixture")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	newSession := func() *sesionPreview {
		t.Helper()
		s, err := nuevaSesionPreview(data, "", "en")
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	guestA, guestB := newSession(), newSession()
	guestA.actualizaRes()
	guestB.actualizaRes()
	// Thread.start is due at logical time zero, so the existing startup drain
	// runs it before the first externally visible snapshot. The test records
	// that real callback and only exposes work still pending after startup.
	if !hasConsoleText(guestA, "thread:ran") || hasConsoleText(guestA, "handler:ran") {
		t.Fatalf("startup Thread callback / delayed Handler boundary is wrong: %v", consoleTexts(guestA))
	}
	if hasConsoleText(guestA, "cancelled:ran") {
		t.Fatalf("removeCallbacks did not cancel its actual DEX Runnable: %v", consoleTexts(guestA))
	}

	beforeA := guestA.m.tareasVirtualesPendientesVista()
	if len(beforeA) != 1 || beforeA[0].Origen != "Handler.dispatchMessage" || beforeA[0].Instante != 100 || beforeA[0].ClaseEjecutable == "" {
		t.Fatalf("unexpected pending guest A queue: %+v", beforeA)
	}
	if len(guestA.m.cola) != 1 || guestA.m.cola[0].orden != beforeA[0].Orden {
		t.Fatalf("snapshot changed the actual queue: %+v", guestA.m.cola)
	}
	wantA := beforeA[0]
	beforeA[0].Origen = "caller mutation must not reach the guest"
	guestA.actualizaRes()
	afterA := guestA.res.TareasVirtualesPendientes
	if len(afterA) != 1 || afterA[0] != wantA || hasConsoleText(guestA, "handler:ran") {
		t.Fatalf("reading the snapshot executed or changed work: tasks=%+v console=%v", afterA, consoleTexts(guestA))
	}
	if len(guestB.res.TareasVirtualesPendientes) != 1 || guestB.res.TareasVirtualesPendientes[0] != wantA {
		t.Fatalf("fresh guest B did not get an independent pending queue: %+v", guestB.res.TareasVirtualesPendientes)
	}

	if err := guestA.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "100"}); err != nil {
		t.Fatal(err)
	}
	guestA.actualizaRes()
	if len(guestA.res.TareasVirtualesPendientes) != 0 || !hasConsoleText(guestA, "handler:ran") || hasConsoleText(guestA, "cancelled:ran") {
		t.Fatalf("guest A did not drain only live callbacks: tasks=%+v console=%v", guestA.res.TareasVirtualesPendientes, consoleTexts(guestA))
	}
	if consoleIndex(guestA, "thread:ran") < 0 || consoleIndex(guestA, "thread:ran") >= consoleIndex(guestA, "handler:ran") {
		t.Fatalf("Thread and delayed Handler callbacks ran out of order: %v", consoleTexts(guestA))
	}
	if len(guestB.m.cola) != 1 || hasConsoleText(guestB, "handler:ran") {
		t.Fatalf("advancing guest A leaked into guest B: tasks=%+v console=%v", guestB.res.TareasVirtualesPendientes, consoleTexts(guestB))
	}

	if err := guestB.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "100"}); err != nil {
		t.Fatal(err)
	}
	guestB.actualizaRes()
	if len(guestB.res.TareasVirtualesPendientes) != 0 || !hasConsoleText(guestB, "handler:ran") {
		t.Fatalf("guest B did not drain its own callback: tasks=%+v console=%v", guestB.res.TareasVirtualesPendientes, consoleTexts(guestB))
	}

	resetGuest := newSession()
	resetGuest.actualizaRes()
	if len(resetGuest.res.TareasVirtualesPendientes) != 1 || hasConsoleText(resetGuest, "handler:ran") {
		t.Fatalf("new guest reset did not start from its own pending queue: tasks=%+v console=%v", resetGuest.res.TareasVirtualesPendientes, consoleTexts(resetGuest))
	}
}
