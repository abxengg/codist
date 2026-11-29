package app

import (
	"fmt"
	"path/filepath"

	cloud "github.com/abxengg/codist-cloud"
	"github.com/abxengg/codist-model"
	"github.com/abxengg/codist/internal/config"
)

// NewModel is the model client for a repository: the model server the person runs, or, when they turned a cloud
// service on for this repository (config.Cloud), that service's model with the person's own key. Then every call
// goes to the cloud model and is seen by the activity screen like any other. Its cost is counted in the data folder,
// for all of the person's repositories together, and once a day reaches the limit the model reports itself not ready,
// so the model lane waits for midnight.
func NewModel(cfg config.Config) (*model.Client, error) {
	c := model.New(cfg.ModelURL, cfg.Model, cfg.ModelCtx)
	if cfg.Cloud == "" {
		return c, nil
	}
	s, ok := cloud.Find(cfg.Cloud)
	if !ok {
		return nil, fmt.Errorf("model.service is %q: give one of %s, or an https:// address; CODIST_CLOUD=off reviews with your own model server", cfg.Cloud, cloud.Names())
	}
	name := cfg.Model
	if name == config.Defaults("").Model { // the local default is no choice of a cloud model: take the service's own
		name = ""
	}
	m, err := cloud.New(s, name)
	if err != nil {
		return nil, fmt.Errorf("%w; CODIST_CLOUD=off reviews with your own model server", err)
	}
	spend, err := cloud.NewSpend(filepath.Join(cfg.DataDir, "cloud-spend"))
	if err != nil {
		return nil, err
	}
	if err := m.Limit(spend); err != nil {
		return nil, err
	}
	c.Name, c.Remote = m.Name, m
	return c, nil
}
