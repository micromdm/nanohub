// Package dmadapter adapts KMFDDM directly to NanoMDM.
package ddmadapter

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jessepeterson/kmfddm/ddm"
	ddmstatus "github.com/jessepeterson/kmfddm/ddm/status"
	"github.com/jessepeterson/kmfddm/logkeys"
	"github.com/jessepeterson/kmfddm/storage"
	"github.com/micromdm/nanolib/log"
	"github.com/micromdm/nanolib/log/ctxlog"
	"github.com/micromdm/nanomdm/mdm"
)

// ErrUnknownDMEndpoint occurs when an unknown "Endpoint" field value
// is in the DeclarativeManagement check-in message.
var ErrUnknownDMEndpoint = errors.New("unknown DM endpoint in check-in")

// StatusIDFns generate IDs for status reports.
type StatusIDFn func(*mdm.Request, *ddm.StatusReport) (string, error)

// StatusHandler handles DDM status reports given the check-in request they
// arrived on. Handlers share r and must not modify it.
type StatusHandler interface {
	HandleStatusReport(r *mdm.Request, report *ddm.StatusReport) error
}

// StatusHandlerFunc adapts a function to a StatusHandler.
type StatusHandlerFunc func(r *mdm.Request, report *ddm.StatusReport) error

// HandleStatusReport calls f(r, report).
func (f StatusHandlerFunc) HandleStatusReport(r *mdm.Request, report *ddm.StatusReport) error {
	return f(r, report)
}

// AdaptStatusHandler adapts the KMFDDM status handler h to a StatusHandler,
// passing it r.Context() and r.ID.
func AdaptStatusHandler(h ddm.StatusHandler) StatusHandler {
	if h == nil {
		panic("nil status handler")
	}

	return StatusHandlerFunc(func(r *mdm.Request, report *ddm.StatusReport) error {
		return h.HandleStatusReport(r.Context(), r.ID, report)
	})
}

// DMAdapter adapts KMFDDM to NanoMDM.
type DMAdapter struct {
	logger           log.Logger
	declarationStore storage.EnrollmentDeclarationStorage
	statusHandlers   []StatusHandler
	statusIDFn       StatusIDFn
}

// Options configure the adapter.
type Option func(*DMAdapter) error

// WithLogger tells the adapter to log to logger.
func WithLogger(logger log.Logger) Option {
	if logger == nil {
		panic("nil logger")
	}

	return func(dma *DMAdapter) error {
		dma.logger = logger
		return nil
	}
}

// WithStatusIDFn sets the status report ID generator function.
func WithStatusIDFn(f StatusIDFn) Option {
	return func(dma *DMAdapter) error {
		dma.statusIDFn = f
		return nil
	}
}

// WithStatusHandler adds h to the handlers that receive status reports.
// May be specified multiple times. Handlers are run in the order they
// were added; the first handler to return an error stops the rest.
// If no handlers are added status reports are not parsed.
//
// To store status reports wrap [storage.NewStatusStoreHandler] with
// [AdaptStatusHandler]. Likewise for any other KMFDDM [ddm.StatusHandler].
func WithStatusHandler(h StatusHandler) Option {
	return func(dma *DMAdapter) error {
		if h == nil {
			return errors.New("nil status handler")
		}
		dma.statusHandlers = append(dma.statusHandlers, h)
		return nil
	}
}

// New creates a new KMFDDM to NanoMDM adapter.
func New(declarationStore storage.EnrollmentDeclarationStorage, opts ...Option) (*DMAdapter, error) {
	if declarationStore == nil {
		panic("nil declaration store")
	}

	a := &DMAdapter{
		declarationStore: declarationStore,
		logger:           log.NopLogger,
	}

	for _, opt := range opts {
		if err := opt(a); err != nil {
			return nil, err
		}
	}

	return a, nil
}

// handleStatus handles DM status reports from the client.
// It parses the report and dispatches it to the status handlers.
func (dma *DMAdapter) handleStatus(r *mdm.Request, msg *mdm.DeclarativeManagement) error {
	logger := ctxlog.Logger(r.Context(), dma.logger)

	if len(dma.statusHandlers) < 1 {
		logger.Debug(logkeys.Message, "no status handlers")
		return nil
	}

	status := &ddm.StatusReport{
		Raw:    msg.Data,
		Status: new(ddmstatus.StatusReport),
	}

	// note that a JSON type mismatch anywhere fails the whole report.
	if err := json.Unmarshal(status.Raw, status.Status); err != nil {
		return fmt.Errorf("parsing status: %w", err)
	}

	if dma.statusIDFn != nil {
		// if we have a status ID generator, run it to get the string ID
		// for logging and storage keys
		var err error
		status.ID, err = dma.statusIDFn(r, status)
		if err != nil {
			logger.Info(logkeys.Message, "generate status id", logkeys.Error, err)
		}
	}

	logger = logger.With(
		logkeys.StatusID, status.ID,
		logkeys.FullReport, status.IsFullReport(),
	)

	for i, h := range dma.statusHandlers {
		if err := h.HandleStatusReport(r, status); err != nil {
			logger.Info(logkeys.Message, fmt.Sprintf("handling status report %d", i), logkeys.Error, err)
			return fmt.Errorf("handling status: %w", err)
		}
	}

	logger.Debug(logkeys.Message, "handled status report")
	return nil
}

// handleTokens handles the retrieval of DM client tokens.
func (dma *DMAdapter) handleTokens(r *mdm.Request) ([]byte, error) {
	ret, err := dma.declarationStore.RetrieveTokensJSON(r.Context(), r.ID)
	if err != nil {
		return ret, fmt.Errorf("retrieving tokens: %w", err)
	}

	ctxlog.Logger(r.Context(), dma.logger).Debug("msg", "retrieved tokens")
	return ret, nil
}

// handleDeclarationItems handles the retrieval of DM client declaration items.
func (dma *DMAdapter) handleDeclarationItems(r *mdm.Request) ([]byte, error) {
	ret, err := dma.declarationStore.RetrieveDeclarationItemsJSON(r.Context(), r.ID)
	if err != nil {
		return ret, fmt.Errorf("retrieving declaration items: %w", err)
	}

	ctxlog.Logger(r.Context(), dma.logger).Debug("msg", "retrieved declaration items")
	return ret, nil
}

// handleDeclaration handles the declaration retrieval DM endpoint.
func (dma *DMAdapter) handleDeclaration(r *mdm.Request, path string) ([]byte, error) {
	declarationType, declarationID, err := ddm.ParseDeclarationPath(path)
	if err != nil {
		return nil, fmt.Errorf("parsing declaration path: %s: %w", path, err)
	}

	logger := ctxlog.Logger(r.Context(), dma.logger).With(
		logkeys.DeclarationType, declarationType,
		logkeys.DeclarationID, declarationID,
	)

	ret, err := dma.declarationStore.RetrieveEnrollmentDeclarationJSON(r.Context(), declarationID, declarationType, r.ID)
	if err != nil {
		// log the error with the additional context
		logger.Info("msg", "retrieving declaration", "err", err)
		return ret, fmt.Errorf("retrieveing declaration: %s: %w", declarationID, err)
	}

	logger.Debug("msg", "retrieved declaration")
	return ret, nil
}

// DeclarativeManagement adapts DMAdapter to NanoMDM.
// This is the primary DM handler for the four DM protocol endpoints.
func (dma *DMAdapter) DeclarativeManagement(r *mdm.Request, msg *mdm.DeclarativeManagement) ([]byte, error) {
	if r == nil {
		return nil, errors.New("nil request")
	}
	if msg == nil {
		return nil, errors.New("nil message")
	}

	switch msg.Endpoint {
	case "status":
		return nil, dma.handleStatus(r, msg)
	case "tokens":
		return dma.handleTokens(r)
	case "declaration-items":
		return dma.handleDeclarationItems(r)
	}

	const declarationPrefix = "declaration/"
	if strings.HasPrefix(msg.Endpoint, declarationPrefix) {
		return dma.handleDeclaration(r, msg.Endpoint[len(declarationPrefix):])
	}

	return nil, fmt.Errorf("%w: %s", ErrUnknownDMEndpoint, msg.Endpoint)
}
