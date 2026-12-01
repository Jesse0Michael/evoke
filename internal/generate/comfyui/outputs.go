package comfyui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/jesse0michael/evoke/internal/generate"
)

// saveNode is the node id every template gives its Image Saver. Its images are
// the generation's result; every other output (per-stage debug frames) is not.
const saveNode = "save"

// historyEntry is one prompt's record in ComfyUI's /history response. The entry
// is absent until the prompt finishes, successfully or not.
type historyEntry struct {
	Outputs map[string]struct {
		Images []struct {
			Filename  string `json:"filename"`
			Subfolder string `json:"subfolder"`
			Type      string `json:"type"`
		} `json:"images"`
	} `json:"outputs"`
	Status struct {
		StatusStr string `json:"status_str"`
		Completed bool   `json:"completed"`
		// Messages are [event, payload] pairs; only execution_error carries
		// anything worth reporting.
		Messages []json.RawMessage `json:"messages"`
	} `json:"status"`
}

// AwaitSaved blocks until the prompt finishes and returns the images its Image
// Saver wrote. poll is how long to wait between /history checks.
func (c *Client) AwaitSaved(ctx context.Context, promptID string, poll time.Duration) ([]generate.Output, error) {
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		entry, err := c.history(ctx, promptID)
		if err != nil {
			return nil, err
		}
		if entry != nil {
			return savedOutputs(promptID, entry)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

// history reads one prompt's /history entry, nil while it is still queued or
// running.
func (c *Client) history(ctx context.Context, promptID string) (*historyEntry, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/history/"+url.PathEscape(promptID), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to reach ComfyUI: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ComfyUI returned %d", resp.StatusCode)
	}

	var history map[string]historyEntry
	if err := json.NewDecoder(resp.Body).Decode(&history); err != nil {
		return nil, fmt.Errorf("failed to decode history response: %w", err)
	}
	entry, ok := history[promptID]
	if !ok {
		return nil, nil
	}
	return &entry, nil
}

// savedOutputs reads the result out of a finished entry, turning a failed
// execution into an error carrying ComfyUI's own message.
func savedOutputs(promptID string, entry *historyEntry) ([]generate.Output, error) {
	if entry.Status.StatusStr == "error" {
		return nil, fmt.Errorf("generation %s failed: %s", promptID, executionError(entry.Status.Messages))
	}
	var outputs []generate.Output
	for _, img := range entry.Outputs[saveNode].Images {
		outputs = append(outputs, generate.Output{Filename: img.Filename, Subfolder: img.Subfolder, Type: img.Type})
	}
	if len(outputs) == 0 {
		return nil, fmt.Errorf("generation %s finished without saving an image", promptID)
	}
	return outputs, nil
}

// executionError finds the execution_error message in a status message list.
func executionError(messages []json.RawMessage) string {
	for _, raw := range messages {
		var pair []json.RawMessage
		if err := json.Unmarshal(raw, &pair); err != nil || len(pair) != 2 {
			continue
		}
		var event string
		if err := json.Unmarshal(pair[0], &event); err != nil || event != "execution_error" {
			continue
		}
		var payload struct {
			NodeType         string `json:"node_type"`
			ExceptionMessage string `json:"exception_message"`
		}
		if err := json.Unmarshal(pair[1], &payload); err != nil {
			continue
		}
		return fmt.Sprintf("%s: %s", payload.NodeType, payload.ExceptionMessage)
	}
	return "unknown error"
}

// Download fetches one output file's bytes through ComfyUI's /view endpoint,
// which works whether or not the backend's output directory is on this machine.
func (c *Client) Download(ctx context.Context, out generate.Output) ([]byte, error) {
	q := url.Values{"filename": {out.Filename}, "subfolder": {out.Subfolder}, "type": {out.Type}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/view?"+q.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to reach ComfyUI: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ComfyUI returned %d for %s", resp.StatusCode, out.Filename)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", out.Filename, err)
	}
	return data, nil
}
