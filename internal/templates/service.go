package templates

import (
	"context"
	"strings"

	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
)

// Store persists templates.
type Store interface {
	LoadTemplates(ctx context.Context) ([]storage.TemplateRecord, int64, error)
	SaveTemplates(ctx context.Context, ts []storage.TemplateRecord) error
}

// Service connects the miner to the ingest pipeline and storage.
type Service struct {
	Miner *Miner
	store Store
}

// NewService restores persisted templates and returns a ready miner.
func NewService(ctx context.Context, store Store, cfg Config) (*Service, error) {
	recs, next, err := store.LoadTemplates(ctx)
	if err != nil {
		return nil, err
	}
	existing := make([]Template, len(recs))
	for i, r := range recs {
		existing[i] = Template{ID: r.ID, SourceID: r.SourceID, Tokens: strings.Split(r.Text, " "), Level: r.Level,
			Count: r.Count, FirstSeen: r.FirstSeen, LastSeen: r.LastSeen, Example: r.Example}
	}
	return &Service{Miner: NewMiner(cfg, existing, next), store: store}, nil
}

// Assign sets the entry's template (pipeline hook).
func (s *Service) Assign(e *model.Entry) {
	t, isNew := s.Miner.Assign(e.SourceID, Input(e), e.Level, e.TS)
	e.TemplateID = t.ID
	e.NewTemplate = isNew
}

// Persist saves templates changed since the last call (pipeline AfterWrite hook).
func (s *Service) Persist(ctx context.Context) error {
	dirty := s.Miner.TakeDirty()
	if len(dirty) == 0 {
		return nil
	}
	recs := make([]storage.TemplateRecord, len(dirty))
	for i, t := range dirty {
		recs[i] = ToRecord(t)
	}
	return s.store.SaveTemplates(ctx, recs)
}

// ToRecord converts a mined template to its stored form.
func ToRecord(t Template) storage.TemplateRecord {
	return storage.TemplateRecord{ID: t.ID, SourceID: t.SourceID, Text: t.Text(), Level: t.Level, Count: t.Count,
		FirstSeen: t.FirstSeen, LastSeen: t.LastSeen, Example: t.Example}
}
