package service

import "testing"

func TestApproveFinishedVideoOnly(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	if err := e.svc.SetApproved(id, true); err == nil {
		t.Fatal("a script under review was approved")
	}
	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	if err := e.svc.SetApproved(id, true); err != nil {
		t.Fatal(err)
	}
	list, _ := e.svc.List()
	if len(list) != 1 || !list[0].Approved {
		t.Fatalf("%+v", list)
	}
	// Rendering again takes the approval back: the new video has not been looked at.
	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	if list, _ := e.svc.List(); list[0].Approved || list[0].Status != "READY" {
		t.Fatalf("%+v", list[0])
	}
	if err := e.svc.SetApproved(id, true); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.SetApproved(id, false); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.svc.List(); list[0].Approved {
		t.Fatal("approval not taken back")
	}
}
