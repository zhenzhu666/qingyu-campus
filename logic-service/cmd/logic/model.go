package main

import (
	"context"
	"errors"
	"jobportal/internal/config"
	"jobportal/logic-service/internal/model"
	"os"
	"path/filepath"
	"time"
)

func configuredModel() (model.Matcher, string, error) {
	switch config.Env("AI_MODE", "off") {
	case "off":
		return nil, "", nil
	case "deepseek":
		key, err := os.ReadFile(filepath.Join(config.Env("SECRET_DIR", ".secrets"), "deepseek-key"))
		if err == nil && len(key) > 12 {
			return model.New(string(key)), model.Model, nil
		}
	case "mock":
		if os.Getenv("DB_NAME") == "jobportal_test" {
			return fixtureModel{}, "mock", nil
		}
	}
	return nil, "", errors.New("invalid AI configuration")
}

// Only enabled in the isolated verification project.
type fixtureModel struct{}

func (fixtureModel) Match(ctx context.Context, in model.Input) (model.Response, error) {
	select {
	case <-ctx.Done():
		return model.Response{}, ctx.Err()
	case <-time.After(1800 * time.Millisecond):
	}
	return model.Response{Content: `{"score":82,"highlights":["模拟数据：列出了 Go"],"gaps":[],"questions":["如何处理重复预约？"]}`}, nil
}
