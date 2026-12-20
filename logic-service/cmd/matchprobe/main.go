// One explicit synthetic probe. No user files or database records are read.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"jobportal/logic-service/internal/analysis"
	"jobportal/logic-service/internal/model"
	"os"
	"time"
)

func main() {
	if len(os.Args) != 2 || os.Args[1] != "--live-deepseek" {
		fmt.Println("Offline. Use --live-deepseek for one billable synthetic request.")
		return
	}
	key, err := os.ReadFile(".secrets/deepseek-key")
	if err != nil {
		fmt.Println("MODEL_NOT_CONFIGURED")
		os.Exit(1)
	}
	start := time.Now()
	r, err := model.New(string(key)).Match(context.Background(), model.Input{Requirements: "掌握 Go 与 SQL", Skills: "Go", Projects: "用 Go 实现校园预约接口"})
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	result, err := analysis.Validate(r.Content)
	if err != nil {
		fmt.Println("INVALID_OUTPUT")
		os.Exit(1)
	}
	json.NewEncoder(os.Stdout).Encode(map[string]any{"model": model.Model, "prompt": model.PromptVersion, "elapsedMs": time.Since(start).Milliseconds(), "input": r.InputTokens, "output": r.OutputTokens, "result": result})
}
