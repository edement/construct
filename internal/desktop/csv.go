package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"instrument-workbench/internal/csvsource"
)

func (s *Service) CSVProfiles(ctx context.Context) ([]json.RawMessage, error) {
	return s.store.CSVProfiles(ctx)
}

func (s *Service) SaveCSVProfile(ctx context.Context, draft csvsource.Profile) error {
	draft.Name = strings.TrimSpace(draft.Name)
	if draft.Name == "" || len([]rune(draft.Name)) > 100 {
		return errors.New("введите название профиля до 100 символов")
	}
	encoded, err := json.Marshal(draft)
	if err != nil {
		return err
	}
	if _, err := csvsource.ParseProfile(string(encoded)); err != nil {
		return err
	}
	return s.store.SaveCSVProfile(ctx, draft.Name, encoded)
}

func (s *Service) InspectCSV(ctx context.Context, path string, raw string) (csvsource.Preview, error) {
	profile, err := csvsource.ParseProfile(raw)
	if err != nil {
		return csvsource.Preview{}, err
	}
	return csvsource.Inspect(ctx, path, profile)
}

func (s *Service) ChooseCSV() (string, error) {
	return application.Get().Dialog.OpenFile().AddFilter("CSV", "*.csv").PromptForSingleSelection()
}
