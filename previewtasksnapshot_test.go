package main

import (
	"encoding/json"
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

func consoleCount(s *sesionPreview, want string) int {
	n := 0
	for _, got := range consoleTexts(s) {
		if strings.Contains(got, want) {
			n++
		}
	}
	return n
}

func TestSnapshotTareasVirtualesPendientesTieneLimite(t *testing.T) {
	m := &maquinaDalvik{}
	for i := 0; i < limiteTareasVirtualesPendientesVista+16; i++ {
		m.cola = append(m.cola, tareaReloj{instante: int64(limiteTareasVirtualesPendientesVista + 16 - i), orden: i + 1, origen: "test"})
	}
	pendientes := m.tareasVirtualesPendientesVista()
	if len(pendientes) != limiteTareasVirtualesPendientesVista {
		t.Fatalf("bounded snapshot count=%d, want %d", len(pendientes), limiteTareasVirtualesPendientesVista)
	}
	if pendientes[0].Instante != 1 || pendientes[len(pendientes)-1].Instante != limiteTareasVirtualesPendientesVista {
		t.Fatalf("bounded snapshot has wrong due-time order: first=%+v last=%+v",
			pendientes[0], pendientes[len(pendientes)-1])
	}
	if len(m.cola) != limiteTareasVirtualesPendientesVista+16 || m.cola[0].instante != limiteTareasVirtualesPendientesVista+16 {
		t.Fatalf("bounded snapshot mutated the backing queue: count=%d first=%+v", len(m.cola), m.cola[0])
	}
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
	if guestA.res.TareasVirtualesPendientesTotal != 4 || guestA.res.TareasVirtualesPendientesTruncadas ||
		guestB.res.TareasVirtualesPendientesTotal != 4 || guestB.res.TareasVirtualesPendientesTruncadas {
		t.Fatalf("per-guest queue totals are wrong: A=(%d,%v) B=(%d,%v)",
			guestA.res.TareasVirtualesPendientesTotal, guestA.res.TareasVirtualesPendientesTruncadas,
			guestB.res.TareasVirtualesPendientesTotal, guestB.res.TareasVirtualesPendientesTruncadas)
	}
	wire, err := json.Marshal(guestA.res)
	if err != nil {
		t.Fatal(err)
	}
	var wireSnapshot struct {
		Pending []tareaVirtualPendienteVista `json:"tareasVirtualesPendientes"`
		Total int `json:"tareasVirtualesPendientesTotal"`
		Truncated bool `json:"tareasVirtualesPendientesTruncadas"`
	}
	if err := json.Unmarshal(wire, &wireSnapshot); err != nil || len(wireSnapshot.Pending) != 4 || wireSnapshot.Total != 4 || wireSnapshot.Truncated {
		t.Fatalf("guest API JSON omitted its explicit bounded task snapshot: %+v err=%v json=%s", wireSnapshot, err, wire)
	}
	// Thread.start is due at logical time zero, so the existing startup drain
	// runs it before the first externally visible snapshot. The test records
	// that real callback and only exposes work still pending after startup.
	if !hasConsoleText(guestA, "thread:ran") || hasConsoleText(guestA, "fast-a:ran") || hasConsoleText(guestA, "fast-b:ran") {
		t.Fatalf("startup Thread callback / delayed Handler boundary is wrong: %v", consoleTexts(guestA))
	}
	if hasConsoleText(guestA, "cancelled:ran") {
		t.Fatalf("removeCallbacks did not cancel its actual DEX Runnable: %v", consoleTexts(guestA))
	}

	beforeA := guestA.m.tareasVirtualesPendientesVista()
	if len(beforeA) != 4 {
		t.Fatalf("unexpected pending guest A queue: %+v", beforeA)
	}
	if beforeA[0].Instante != 100 || beforeA[1].Instante != 100 || beforeA[2].Instante != 200 || beforeA[3].Instante != 300 ||
		beforeA[0].Orden >= beforeA[1].Orden || beforeA[2].Orden >= beforeA[3].Orden {
		t.Fatalf("snapshot is not sorted by due time and enqueue order: %+v", beforeA)
	}
	for _, task := range beforeA {
		if task.Origen != "Handler.dispatchMessage" || task.ClaseEjecutable == "" {
			t.Fatalf("snapshot contains invented or incomplete task metadata: %+v", task)
		}
	}
	if len(guestA.m.cola) != 4 || guestA.m.cola[0].instante != 200 || guestA.m.cola[1].instante != 100 ||
		guestA.m.cola[0].orden != beforeA[2].Orden || guestA.m.cola[1].orden != beforeA[0].Orden {
		t.Fatalf("snapshot changed the actual queue: %+v", guestA.m.cola)
	}
	wantA := append([]tareaVirtualPendienteVista(nil), beforeA...)
	beforeA[0].Origen = "caller mutation must not reach the guest"
	guestA.actualizaRes()
	afterA := guestA.res.TareasVirtualesPendientes
	if len(afterA) != len(wantA) || afterA[0] != wantA[0] || hasConsoleText(guestA, "fast-a:ran") {
		t.Fatalf("reading the snapshot executed or changed work: tasks=%+v console=%v", afterA, consoleTexts(guestA))
	}
	if len(guestB.res.TareasVirtualesPendientes) != len(wantA) {
		t.Fatalf("fresh guest B did not get an independent pending queue: %+v", guestB.res.TareasVirtualesPendientes)
	}
	for i := range wantA {
		if guestB.res.TareasVirtualesPendientes[i] != wantA[i] {
			t.Fatalf("guest B metadata differs at %d: got %+v want %+v", i, guestB.res.TareasVirtualesPendientes[i], wantA[i])
		}
	}

	if err := guestA.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "100"}); err != nil {
		t.Fatal(err)
	}
	guestA.actualizaRes()
	if len(guestA.res.TareasVirtualesPendientes) != 2 || !hasConsoleText(guestA, "fast-a:ran") || !hasConsoleText(guestA, "fast-b:ran") ||
		hasConsoleText(guestA, "slow:ran") || hasConsoleText(guestA, "shared:ran") || hasConsoleText(guestA, "cancelled:ran") {
		t.Fatalf("100 ms drain did not run only the due callbacks: tasks=%+v console=%v", guestA.res.TareasVirtualesPendientes, consoleTexts(guestA))
	}
	if consoleIndex(guestA, "thread:ran") >= consoleIndex(guestA, "fast-a:ran") ||
		consoleIndex(guestA, "fast-a:ran") >= consoleIndex(guestA, "fast-b:ran") {
		t.Fatalf("Thread and equal-deadline Handler callbacks ran out of order: %v", consoleTexts(guestA))
	}
	if len(guestA.res.TareasVirtualesPendientes) != 2 || guestA.res.TareasVirtualesPendientes[0].Instante != 200 || guestA.res.TareasVirtualesPendientes[1].Instante != 300 {
		t.Fatalf("remaining snapshot does not preserve due-time order: %+v", guestA.res.TareasVirtualesPendientes)
	}
	if len(guestB.m.cola) != 4 || hasConsoleText(guestB, "fast-a:ran") {
		t.Fatalf("advancing guest A leaked into guest B: tasks=%+v console=%v", guestB.res.TareasVirtualesPendientes, consoleTexts(guestB))
	}

	if err := guestA.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "99"}); err != nil {
		t.Fatal(err)
	}
	guestA.actualizaRes()
	if len(guestA.res.TareasVirtualesPendientes) != 2 || hasConsoleText(guestA, "slow:ran") {
		t.Fatalf("slow callback ran before its due time: tasks=%+v console=%v", guestA.res.TareasVirtualesPendientes, consoleTexts(guestA))
	}
	if err := guestA.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "1"}); err != nil {
		t.Fatal(err)
	}
	guestA.actualizaRes()
	if len(guestA.res.TareasVirtualesPendientes) != 1 || !hasConsoleText(guestA, "slow:ran") || hasConsoleText(guestA, "shared:ran") {
		t.Fatalf("200 ms drain did not leave the 300 ms callback pending: tasks=%+v console=%v", guestA.res.TareasVirtualesPendientes, consoleTexts(guestA))
	}
	if err := guestA.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "100"}); err != nil {
		t.Fatal(err)
	}
	guestA.actualizaRes()
	if len(guestA.res.TareasVirtualesPendientes) != 0 || consoleCount(guestA, "shared:ran") != 1 || consoleCount(guestA, "cancelled:ran") != 0 {
		t.Fatalf("per-handler cancellation or exactly-once dispatch failed: tasks=%+v console=%v", guestA.res.TareasVirtualesPendientes, consoleTexts(guestA))
	}
	if err := guestA.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "100"}); err != nil {
		t.Fatal(err)
	}
	guestA.actualizaRes()
	if consoleCount(guestA, "shared:ran") != 1 || consoleCount(guestA, "slow:ran") != 1 {
		t.Fatalf("a completed callback was dispatched twice: %v", consoleTexts(guestA))
	}

	if len(guestB.m.cola) != 4 || hasConsoleText(guestB, "fast-a:ran") || hasConsoleText(guestB, "shared:ran") {
		t.Fatalf("advancing guest A leaked into guest B: tasks=%+v console=%v", guestB.res.TareasVirtualesPendientes, consoleTexts(guestB))
	}
	if err := guestB.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "100"}); err != nil {
		t.Fatal(err)
	}
	guestB.actualizaRes()
	if consoleIndex(guestB, "fast-a:ran") >= consoleIndex(guestB, "fast-b:ran") || consoleCount(guestB, "slow:ran") != 0 {
		t.Fatalf("guest B's equal-time callbacks were not isolated and ordered: %v", consoleTexts(guestB))
	}
	if err := guestB.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "200"}); err != nil {
		t.Fatal(err)
	}
	guestB.actualizaRes()
	if len(guestB.res.TareasVirtualesPendientes) != 0 || consoleCount(guestB, "shared:ran") != 1 || consoleCount(guestB, "slow:ran") != 1 {
		t.Fatalf("guest B did not independently drain its remaining callbacks: tasks=%+v console=%v", guestB.res.TareasVirtualesPendientes, consoleTexts(guestB))
	}

	resetGuest := newSession()
	resetGuest.actualizaRes()
	if len(resetGuest.res.TareasVirtualesPendientes) != 4 || hasConsoleText(resetGuest, "fast-a:ran") || !hasConsoleText(resetGuest, "thread:ran") {
		t.Fatalf("new guest reset did not start from its own pending queue: tasks=%+v console=%v", resetGuest.res.TareasVirtualesPendientes, consoleTexts(resetGuest))
	}
}
