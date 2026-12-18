package nanohub

import (
	"context"
	"hash"
	"hash/fnv"
	"testing"

	"github.com/jessepeterson/kmfddm/ddm"
	"github.com/jessepeterson/kmfddm/storage/inmem"
	"github.com/micromdm/nanohub/ddmadapter"
	"github.com/micromdm/nanolib/log"
	"github.com/micromdm/nanomdm/mdm"
	"github.com/micromdm/nanomdm/test/enrollment"
)

// recorder is a status handler that records the reports it is given.
type recorder struct {
	reports []*ddm.StatusReport
	stored  []bool // whether the report was already stored when handled
	store   *inmem.InMem
}

func (rec *recorder) HandleStatusReport(r *mdm.Request, report *ddm.StatusReport) error {
	rec.reports = append(rec.reports, report)
	values, err := rec.store.RetrieveStatusValues(r.Context(), []string{r.ID}, "")
	rec.stored = append(rec.stored, err == nil && len(values[r.ID]) > 0)
	return err
}

// sendStatus configures a DM adapter using opts and sends it a status
// report from a new enrollment using ctx. It returns the enrollment ID.
func sendStatus(t *testing.T, ctx context.Context, store *inmem.InMem, opts ...Option) string {
	t.Helper()

	c := newConfig()
	if err := c.runOptions(append([]Option{WithLogger(log.NopLogger)}, opts...)...); err != nil {
		t.Fatal(err)
	}

	a, err := ddmadapter.New(store, c.dmAdapterOpts()...)
	if err != nil {
		t.Fatal(err)
	}

	e, err := enrollment.NewRandomDeviceEnrollment(nil, "com.example.test.topic", "/mdm", "/mdm")
	if err != nil {
		t.Fatal(err)
	}

	msg := &mdm.DeclarativeManagement{
		Enrollment:  *e.GetEnrollment(),
		MessageType: mdm.MessageType{MessageType: "DeclarativeManagement"},
		Endpoint:    "status",
		Data:        []byte(`{"StatusItems":{"device":{"identifier":{"udid":"testUUID"}}}}`),
	}

	if _, err = a.DeclarativeManagement(e.NewMDMRequest(ctx), msg); err != nil {
		t.Fatal(err)
	}

	return e.GetEnrollment().UDID
}

func storedValues(t *testing.T, store *inmem.InMem, id string) int {
	t.Helper()
	values, err := store.RetrieveStatusValues(context.Background(), []string{id}, "")
	if err != nil {
		t.Fatal(err)
	}
	return len(values[id])
}

// TestDMStatusHandlers tests the supported combinations of the status
// store handler and custom status handlers.
func TestDMStatusHandlers(t *testing.T) {
	ctx := context.Background()

	t.Run("none", func(t *testing.T) {
		store := inmem.New(func() hash.Hash { return fnv.New128() })
		id := sendStatus(t, ctx, store)
		if have, want := storedValues(t, store, id), 0; have != want {
			t.Errorf("stored values: have: %v, want: %v", have, want)
		}
	})

	t.Run("store", func(t *testing.T) {
		store := inmem.New(func() hash.Hash { return fnv.New128() })
		id := sendStatus(t, ctx, store, WithDMStatusStore(store))
		if have, want := storedValues(t, store, id), 1; have != want {
			t.Errorf("stored values: have: %v, want: %v", have, want)
		}
	})

	t.Run("custom", func(t *testing.T) {
		store := inmem.New(func() hash.Hash { return fnv.New128() })
		rec := &recorder{store: store}
		id := sendStatus(t, ctx, store, WithDMStatusHandler(rec))
		if have, want := len(rec.reports), 1; have != want {
			t.Fatalf("handled reports: have: %v, want: %v", have, want)
		}
		if have, want := storedValues(t, store, id), 0; have != want {
			t.Errorf("stored values: have: %v, want: %v", have, want)
		}
	})

	t.Run("custom-kmfddm", func(t *testing.T) {
		store := inmem.New(func() hash.Hash { return fnv.New128() })
		var handledID string
		h := ddm.StatusHandlerFunc(func(_ context.Context, enrollmentID string, _ *ddm.StatusReport) error {
			handledID = enrollmentID
			return nil
		})
		id := sendStatus(t, ctx, store, WithDMStatusHandler(ddmadapter.AdaptStatusHandler(h)))
		if have, want := handledID, id; have != want {
			t.Errorf("handled enrollment ID: have: %v, want: %v", have, want)
		}
	})

	t.Run("store+custom", func(t *testing.T) {
		store := inmem.New(func() hash.Hash { return fnv.New128() })
		rec := &recorder{store: store}
		// specify the custom handler first: the store handler should still run first
		id := sendStatus(t, ctx, store, WithDMStatusHandler(rec), WithDMStatusStore(store))
		if have, want := len(rec.reports), 1; have != want {
			t.Fatalf("handled reports: have: %v, want: %v", have, want)
		}
		if !rec.stored[0] {
			t.Error("custom handler ran before the status was stored")
		}
		if have, want := storedValues(t, store, id), 1; have != want {
			t.Errorf("stored values: have: %v, want: %v", have, want)
		}
	})
}

// TestDMStatusID tests the selection of the status report ID.
func TestDMStatusID(t *testing.T) {
	idFn := func(id string) ddmadapter.StatusIDFn {
		return func(*mdm.Request, *ddm.StatusReport) (string, error) { return id, nil }
	}

	for _, tc := range []struct {
		name string
		opts []Option
		want string
	}{
		{"default", nil, ""},
		{"status-id-fn", []Option{WithDMStatusIDFn(idFn("statusID"))}, "statusID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := inmem.New(func() hash.Hash { return fnv.New128() })
			rec := &recorder{store: store}
			sendStatus(t, context.Background(), store, append(tc.opts, WithDMStatusHandler(rec))...)
			if have, want := len(rec.reports), 1; have != want {
				t.Fatalf("handled reports: have: %v, want: %v", have, want)
			}
			if have, want := rec.reports[0].ID, tc.want; have != want {
				t.Errorf("status ID: have: %q, want: %q", have, want)
			}
		})
	}
}

func TestDMStatusNilOptions(t *testing.T) {
	for name, opt := range map[string]Option{
		"store":   WithDMStatusStore(nil),
		"handler": WithDMStatusHandler(nil),
		"id-fn":   WithDMStatusIDFn(nil),
	} {
		if err := newConfig().runOptions(opt); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}
