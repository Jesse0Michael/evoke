package comfyui

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/jesse0michael/evoke/internal/generate"
)

func TestClient_AwaitSaved(t *testing.T) {
	tests := []struct {
		name      string
		responses []string // served in order; the last repeats
		expected  []generate.Output
		wantError bool
	}{
		{
			name: "waits while queued, then returns only the saver's images",
			responses: []string{
				`{}`,
				`{"test-prompt": {"outputs": {
					"base_debug": {"images": [{"filename": "1_base.png", "subfolder": "images/tmp", "type": "output"}]},
					"save": {"images": [{"filename": "gem_00001_.png", "subfolder": "images/gem", "type": "output"}]}
				}, "status": {"status_str": "success", "completed": true}}}`,
			},
			expected: []generate.Output{{Filename: "gem_00001_.png", Subfolder: "images/gem", Type: "output"}},
		},
		{
			name: "a failed execution reports ComfyUI's message",
			responses: []string{
				`{"test-prompt": {"outputs": {}, "status": {"status_str": "error", "completed": false, "messages": [
					["execution_start", {"prompt_id": "test-prompt"}],
					["execution_error", {"node_type": "CheckpointLoaderSimple", "exception_message": "missing checkpoint"}]
				]}}}`,
			},
			wantError: true,
		},
		{
			name: "finishing without a saved image is an error",
			responses: []string{
				`{"test-prompt": {"outputs": {}, "status": {"status_str": "success", "completed": true}}}`,
			},
			wantError: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, "/history/test-prompt", r.URL.Path)
				_, _ = w.Write([]byte(tt.responses[min(calls, len(tt.responses)-1)]))
				calls++
			}))
			defer srv.Close()

			outputs, err := New(srv.URL).AwaitSaved(t.Context(), "test-prompt", time.Millisecond)

			require.Equal(t, tt.expected, outputs)
			require.Equal(t, tt.wantError, err != nil)
		})
	}
}

func TestClient_Download(t *testing.T) {
	tests := []struct {
		name      string
		output    generate.Output
		status    int
		expected  []byte
		wantError bool
	}{
		{
			name:     "fetches through /view with the output's location",
			output:   generate.Output{Filename: "gem 00001.png", Subfolder: "images/gem", Type: "output"},
			status:   http.StatusOK,
			expected: []byte("test-png"),
		},
		{
			name:      "a missing file is an error",
			output:    generate.Output{Filename: "gone.png", Type: "output"},
			status:    http.StatusNotFound,
			wantError: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, "/view", r.URL.Path)
				require.Equal(t, tt.output.Filename, r.URL.Query().Get("filename"))
				require.Equal(t, tt.output.Subfolder, r.URL.Query().Get("subfolder"))
				require.Equal(t, tt.output.Type, r.URL.Query().Get("type"))
				w.WriteHeader(tt.status)
				if tt.status == http.StatusOK {
					_, _ = w.Write([]byte("test-png"))
				}
			}))
			defer srv.Close()

			data, err := New(srv.URL).Download(t.Context(), tt.output)

			require.Equal(t, tt.expected, data)
			require.Equal(t, tt.wantError, err != nil)
		})
	}
}
