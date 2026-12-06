package httpapi

import "testing"

func TestOnlyExplicitReadingCreatesHistory(t *testing.T) {
	e := newEnv(t, "2026-12-06", 3)
	e.guestLogin(t)
	drawn := map[int]bool{}
	var readPath string
	for i := 0; i < 2; i++ {
		code, b := e.do(t, "POST", "/api/v1/today/draw", "{}", map[string]string{"Idempotency-Key": "draw-" + itoa(i)})
		if code != 200 {
			t.Fatal(b)
		}
		no := int(num(data(b)["justDrawn"].(map[string]any), "cardNo"))
		drawn[no] = true
		readPath = "/api/v1/cards/" + itoa(no)
	}
	_, b := e.do(t, "GET", "/api/v1/trajectory", "", nil)
	if len(data(b)["timeline"].([]any)) != 0 {
		t.Fatal("previews must not become history")
	}
	if code, b := e.do(t, "GET", readPath, "", nil); code != 200 {
		t.Fatal(b)
	}
	_, b = e.do(t, "GET", "/api/v1/trajectory", "", nil)
	if len(data(b)["timeline"].([]any)) != 0 {
		t.Fatal("GET must not write history")
	}
	for i := 0; i < 2; i++ {
		code, b := e.do(t, "POST", readPath+"/read", "{}", map[string]string{"Idempotency-Key": "read-" + itoa(i)})
		if code != 200 {
			t.Fatal(b)
		}
	}
	_, b = e.do(t, "GET", "/api/v1/trajectory", "", nil)
	if len(data(b)["timeline"].([]any)) != 1 {
		t.Fatal("re-reading must not duplicate history")
	}
	unrevealed := 42
	for drawn[unrevealed] {
		unrevealed++
	}
	code, b := e.do(t, "POST", "/api/v1/cards/"+itoa(unrevealed)+"/read", "{}", map[string]string{"Idempotency-Key": "forbidden"})
	if code != 403 {
		t.Fatalf("unrevealed content accepted: %v", b)
	}
}
