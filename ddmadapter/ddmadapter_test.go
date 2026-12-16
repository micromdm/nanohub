package ddmadapter

import (
	"context"
	"errors"
	"fmt"
	"hash"
	"hash/fnv"
	"testing"

	"github.com/jessepeterson/kmfddm/ddm"
	"github.com/jessepeterson/kmfddm/storage"
	"github.com/jessepeterson/kmfddm/storage/inmem"
	"github.com/micromdm/nanomdm/mdm"
	"github.com/micromdm/nanomdm/test/enrollment"
)

const testStatusJSON = `{
    "FullReport": true,
    "StatusItems": {
        "device": {
            "identifier": {
                "udid": "testUUID"
            }
        }
    }
}`

// newStatusMsg creates a new random device enrollment and a status
// DDM check-in message for it containing data.
func newStatusMsg(t *testing.T, data string) (*enrollment.Enrollment, *mdm.DeclarativeManagement) {
	t.Helper()
	e, err := enrollment.NewRandomDeviceEnrollment(nil, "com.example.test.topic", "/mdm", "/mdm")
	if err != nil {
		t.Fatal(err)
	}
	return e, &mdm.DeclarativeManagement{
		Enrollment:  *e.GetEnrollment(),
		MessageType: mdm.MessageType{MessageType: "DeclarativeManagement"},
		Endpoint:    "status",
		Data:        []byte(data),
	}
}

// recorder is a status handler that records the requests and reports it is given.
type recorder struct {
	requests []*mdm.Request
	reports  []*ddm.StatusReport
	err      error
}

func (rec *recorder) HandleStatusReport(r *mdm.Request, report *ddm.StatusReport) error {
	rec.requests = append(rec.requests, r)
	rec.reports = append(rec.reports, report)
	return rec.err
}

// TestStatus verifies that status reports are parsed, given an ID, and
// dispatched to the status store handler and then a custom handler.
func TestStatus(t *testing.T) {
	s := inmem.New(func() hash.Hash { return fnv.New128() })

	e, msg := newStatusMsg(t, testStatusJSON)
	id := e.GetEnrollment().UDID

	var storedFirst bool
	custom := StatusHandlerFunc(func(r *mdm.Request, _ *ddm.StatusReport) error {
		// the store handler should have already run
		values, err := s.RetrieveStatusValues(r.Context(), []string{r.ID}, "")
		storedFirst = err == nil && len(values[r.ID]) > 0
		return err
	})
	rec := new(recorder)

	a, err := New(s,
		WithStatusHandler(AdaptStatusHandler(storage.NewStatusStoreHandler(s, nil))),
		WithStatusHandler(custom),
		WithStatusHandler(rec),
		WithStatusIDFn(func(_ *mdm.Request, _ *ddm.StatusReport) (string, error) {
			return "testStatusID", nil
		}),
	)
	if err != nil {
		t.Fatal(err)
	}

	r, err := a.DeclarativeManagement(e.NewMDMRequest(context.Background()), msg)
	if err != nil {
		t.Fatal(err)
	}

	if len(r) != 0 {
		// a DDM status check-in message should not return any data
		t.Error("non-zero length DM result")
	}

	if !storedFirst {
		t.Error("custom handler ran before the status was stored")
	}

	if have, want := len(rec.reports), 1; have != want {
		t.Fatalf("handled reports: have: %v, want: %v", have, want)
	}
	report := rec.reports[0]

	if have, want := report.ID, "testStatusID"; have != want {
		t.Errorf("status ID: have: %v, want: %v", have, want)
	}

	if !report.IsFullReport() {
		t.Error("expected full report")
	}

	// the report should be parsed into the generated status structures
	if udid := report.Status.StatusItems.Device.Identifier.UDID; udid == nil || *udid != "testUUID" {
		t.Errorf("parsed udid: have: %v, want: %v", udid, "testUUID")
	}

	// and the status store handler should have collected the value
	values, err := s.RetrieveStatusValues(context.Background(), []string{id}, "")
	if err != nil {
		t.Fatal(err)
	}
	if have, want := len(values[id]), 1; have != want {
		t.Fatalf("stored values: have: %v, want: %v", have, want)
	}
	if have, want := values[id][0].Value, "testUUID"; have != want {
		t.Errorf("stored value: have: %v, want: %v", have, want)
	}
	if have, want := values[id][0].StatusID, "testStatusID"; have != want {
		t.Errorf("stored status ID: have: %v, want: %v", have, want)
	}
}

// TestStatusHandlerError verifies that a handler error is returned and
// stops any later handlers.
func TestStatusHandlerError(t *testing.T) {
	s := inmem.New(func() hash.Hash { return fnv.New128() })
	errTest := errors.New("test error")
	first := &recorder{err: errTest}
	second := new(recorder)

	a, err := New(s, WithStatusHandler(first), WithStatusHandler(second))
	if err != nil {
		t.Fatal(err)
	}

	e, msg := newStatusMsg(t, testStatusJSON)
	_, err = a.DeclarativeManagement(e.NewMDMRequest(context.Background()), msg)
	if !errors.Is(err, errTest) {
		t.Errorf("have: %v, want: %v", err, errTest)
	}

	if have, want := len(first.reports), 1; have != want {
		t.Errorf("first handler reports: have: %v, want: %v", have, want)
	}
	if have, want := len(second.reports), 0; have != want {
		t.Errorf("second handler reports: have: %v, want: %v", have, want)
	}
}

// TestStatusRequest verifies that handlers are given the same check-in
// request that the adapter received.
func TestStatusRequest(t *testing.T) {
	s := inmem.New(func() hash.Hash { return fnv.New128() })
	first, second := new(recorder), new(recorder)

	a, err := New(s, WithStatusHandler(first), WithStatusHandler(second))
	if err != nil {
		t.Fatal(err)
	}

	e, msg := newStatusMsg(t, testStatusJSON)
	r := e.NewMDMRequest(context.Background())
	r.Params = map[string]string{"instance": "testInstance"}

	if _, err = a.DeclarativeManagement(r, msg); err != nil {
		t.Fatal(err)
	}

	for name, rec := range map[string]*recorder{"first": first, "second": second} {
		if have, want := len(rec.requests), 1; have != want {
			t.Fatalf("%s: handled requests: have: %v, want: %v", name, have, want)
		}
		have := rec.requests[0]
		if have != r {
			t.Errorf("%s: handler was not given the check-in request", name)
		}
		if have, want := have.Params["instance"], "testInstance"; have != want {
			t.Errorf("%s: instance param: have: %v, want: %v", name, have, want)
		}
		if have, want := have.Type, mdm.EnrollType(mdm.Device); have != want {
			t.Errorf("%s: enrollment type: have: %v, want: %v", name, have, want)
		}
		if have, want := have.ID, e.GetEnrollment().UDID; have != want {
			t.Errorf("%s: enrollment ID: have: %v, want: %v", name, have, want)
		}
	}
}

// TestStatusHandlerOrder verifies that handlers run in the order they
// were added.
func TestStatusHandlerOrder(t *testing.T) {
	s := inmem.New(func() hash.Hash { return fnv.New128() })

	var order []int
	handler := func(i int) Option {
		return WithStatusHandler(StatusHandlerFunc(func(*mdm.Request, *ddm.StatusReport) error {
			order = append(order, i)
			return nil
		}))
	}

	a, err := New(s, handler(0), handler(1), handler(2))
	if err != nil {
		t.Fatal(err)
	}

	e, msg := newStatusMsg(t, testStatusJSON)
	if _, err = a.DeclarativeManagement(e.NewMDMRequest(context.Background()), msg); err != nil {
		t.Fatal(err)
	}

	if have, want := fmt.Sprint(order), "[0 1 2]"; have != want {
		t.Errorf("handler order: have: %v, want: %v", have, want)
	}
}

// TestAdaptStatusHandler verifies that KMFDDM status handlers are
// given the request's context and enrollment ID, and the same report.
func TestAdaptStatusHandler(t *testing.T) {
	type ctxKey struct{}
	errTest := errors.New("test error")

	var (
		haveCtx    context.Context
		haveID     string
		haveReport *ddm.StatusReport
	)
	h := AdaptStatusHandler(ddm.StatusHandlerFunc(func(ctx context.Context, enrollmentID string, report *ddm.StatusReport) error {
		haveCtx, haveID, haveReport = ctx, enrollmentID, report
		return errTest
	}))

	e, _ := newStatusMsg(t, testStatusJSON)
	r := e.NewMDMRequest(context.WithValue(context.Background(), ctxKey{}, "testValue"))
	report := new(ddm.StatusReport)

	if err := h.HandleStatusReport(r, report); !errors.Is(err, errTest) {
		t.Errorf("error: have: %v, want: %v", err, errTest)
	}

	if haveCtx == nil {
		t.Fatal("nil context")
	}
	if have, want := haveCtx.Value(ctxKey{}), "testValue"; have != want {
		t.Errorf("context value: have: %v, want: %v", have, want)
	}
	if have, want := haveID, r.ID; have != want {
		t.Errorf("enrollment ID: have: %v, want: %v", have, want)
	}
	if haveReport != report {
		t.Error("handler was not given the same report")
	}
}

// TestStatusParseError verifies that a status report that does not
// match the generated status structures is rejected before dispatch.
func TestStatusParseError(t *testing.T) {
	s := inmem.New(func() hash.Hash { return fnv.New128() })
	rec := new(recorder)

	a, err := New(s, WithStatusHandler(rec))
	if err != nil {
		t.Fatal(err)
	}

	// FullReport should be a boolean
	e, msg := newStatusMsg(t, `{"FullReport": "yes"}`)
	_, err = a.DeclarativeManagement(e.NewMDMRequest(context.Background()), msg)
	if err == nil {
		t.Error("expected error")
	}

	if have, want := len(rec.reports), 0; have != want {
		t.Errorf("handled reports: have: %v, want: %v", have, want)
	}
}

// TestStatusNoHandlers verifies that without any status handlers status
// reports are accepted without being parsed.
func TestStatusNoHandlers(t *testing.T) {
	s := inmem.New(func() hash.Hash { return fnv.New128() })

	a, err := New(s)
	if err != nil {
		t.Fatal(err)
	}

	// invalid JSON: would fail if parsed
	e, msg := newStatusMsg(t, `{`)
	if _, err = a.DeclarativeManagement(e.NewMDMRequest(context.Background()), msg); err != nil {
		t.Error(err)
	}
}

func TestNilStatusHandler(t *testing.T) {
	s := inmem.New(func() hash.Hash { return fnv.New128() })
	if _, err := New(s, WithStatusHandler(nil)); err == nil {
		t.Error("expected error")
	}
}

func TestAdaptStatusHandlerNil(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("expected panic")
		}
	}()
	AdaptStatusHandler(nil)
}
