package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestManagedChannelModelDiff protects the mirroring contract for a managed
// channel: upstream removals must shrink the local model list (otherwise the
// gateway keeps advertising and routing to a model upstream answers with 404),
// and reordering or an unusable upstream response must never rewrite it.
func TestManagedChannelModelDiff(t *testing.T) {
	tests := []struct {
		name        string
		current     string
		upstream    []string
		wantNext    string
		wantAdded   []string
		wantRemoved []string
		wantChanged bool
	}{
		{
			name:        "identical list keeps the stored value",
			current:     "gpt-6-astra,gpt-6.1-sol",
			upstream:    []string{"gpt-6-astra", "gpt-6.1-sol"},
			wantNext:    "gpt-6-astra,gpt-6.1-sol",
			wantChanged: false,
		},
		{
			name:        "reordered and spaced list is not a change",
			current:     "gpt-6-astra, gpt-6.1-sol,,gpt-6-sol",
			upstream:    []string{"gpt-6.1-sol", "gpt-6-sol", "gpt-6-astra"},
			wantNext:    "gpt-6-astra, gpt-6.1-sol,,gpt-6-sol",
			wantChanged: false,
		},
		{
			name:        "retired model is dropped",
			current:     "gpt-5.6-sol,gpt-6-astra,gpt-6-sol,gpt-6.1-sol",
			upstream:    []string{"gpt-6-astra", "gpt-6.1-sol"},
			wantNext:    "gpt-6-astra,gpt-6.1-sol",
			wantRemoved: []string{"gpt-5.6-sol", "gpt-6-sol"},
			wantChanged: true,
		},
		{
			name:        "new model is added",
			current:     "gpt-6-astra",
			upstream:    []string{"gpt-6-astra", "gpt-6.2-sol"},
			wantNext:    "gpt-6-astra,gpt-6.2-sol",
			wantAdded:   []string{"gpt-6.2-sol"},
			wantChanged: true,
		},
		{
			name:        "additions and removals are reported separately",
			current:     "gpt-6-sol,gpt-6-astra",
			upstream:    []string{"gpt-6-astra", "gpt-6.1-sol", "gpt-6.1-sol"},
			wantNext:    "gpt-6-astra,gpt-6.1-sol",
			wantAdded:   []string{"gpt-6.1-sol"},
			wantRemoved: []string{"gpt-6-sol"},
			wantChanged: true,
		},
		{
			// A hiccup upstream (or a listing filtered down to nothing) must not
			// empty a managed channel: every bound key would lose the group.
			name:        "empty upstream listing never clears the channel",
			current:     "gpt-6-astra,gpt-6.1-sol",
			upstream:    nil,
			wantNext:    "gpt-6-astra,gpt-6.1-sol",
			wantChanged: false,
		},
		{
			name:        "blank upstream entries are ignored",
			current:     "gpt-6-astra",
			upstream:    []string{" ", ""},
			wantNext:    "gpt-6-astra",
			wantChanged: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			next, added, removed, changed := managedChannelModelDiff(test.current, test.upstream)
			assert.Equal(t, test.wantChanged, changed)
			assert.Equal(t, test.wantNext, next)
			assert.ElementsMatch(t, test.wantAdded, added)
			assert.ElementsMatch(t, test.wantRemoved, removed)
		})
	}
}

// TestFilterManagedModels protects the policy deciding which upstream models may
// be mirrored onto a managed channel: a retired generation or an image model
// must never reach the local model list, and a model the pricing tables cannot
// bill must not either, because every request to it would fail with "price not
// configured".
func TestFilterManagedModels(t *testing.T) {
	prefixes := []string{"gpt-5.6", "gpt-6", "claude-fable-5"}
	ratios := map[string]float64{
		"gpt-5.6-terra":    1.25,
		"*-openai-compact": 2.5,
		"claude-fable-5-1": 4,
		"claude-opus-4-8":  2.5,
		"gpt-5.5":          1.25,
		"gpt-image-2":      0,
	}
	prices := map[string]float64{}
	exprs := map[string]string{
		"gpt-6-astra":      `tier("flat", p * 10 + c * 50)`,
		"gpt-6.2-sol":      `tier("flat", p * 2 + c * 10)`,
		"claude-fable-5-2": `tier("flat", p * 8 + c * 40)`,
		"gpt-5.5":          `tier("flat", p * 1 + c * 5)`,
	}
	modes := map[string]string{
		"gpt-6-astra":      "tiered_expr",
		"gpt-6.2-sol":      "tiered_expr",
		"claude-fable-5-2": "tiered_expr",
	}

	tests := []struct {
		name  string
		model string
		want  bool
	}{
		{name: "current model with a tiered expression is kept", model: "gpt-6.2-sol", want: true},
		{name: "current model with a flat ratio is kept", model: "gpt-5.6-terra", want: true},
		{name: "compact variant is kept through the wildcard ratio", model: "gpt-5.6-sol-openai-compact", want: true},
		{name: "allowed family without a price is dropped", model: "claude-fable-5.1", want: false},
		{name: "retired generation is dropped even though it has a price", model: "gpt-5.5", want: false},
		{name: "image model is dropped", model: "gpt-image-2", want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := filterManagedModels([]string{tc.model}, prefixes, ratios, prices, exprs, modes)
			if tc.want {
				require.Equal(t, []string{tc.model}, got)
				return
			}
			require.Empty(t, got)
		})
	}

	t.Run("keeps input order and keeps only allowed priced models", func(t *testing.T) {
		got := filterManagedModels(
			[]string{"gpt-6-astra", "gpt-4o", "gpt-6.2-sol", "gpt-image-2", "gpt-5.6-terra"},
			prefixes, ratios, prices, exprs, modes,
		)
		require.Equal(t, []string{"gpt-6-astra", "gpt-6.2-sol", "gpt-5.6-terra"}, got)
	})

	t.Run("empty prefix list keeps nothing", func(t *testing.T) {
		require.Empty(t, filterManagedModels([]string{"gpt-6-astra"}, nil, ratios, prices, exprs, modes))
	})
}

// TestManagedChannelModelNotices protects the switch that decides whether model
// drift reaches the notification channel: the mirrored channel is rewritten
// either way, so the gate must only drop the message, never the state.
func TestManagedChannelModelNotices(t *testing.T) {
	changes := []managedChannelModelChange{
		{
			channelName: "1208",
			groupName:   "不降智 Pro",
			added:       []string{"gpt-6.2-astra", "gpt-6.2-sol"},
		},
		{
			channelName: "聪明 / 稳定分组",
			groupName:   "原生账号",
			removed:     []string{"gpt-6.2-sol"},
		},
	}

	t.Run("disabled switch drops every notice", func(t *testing.T) {
		require.Empty(t, managedChannelModelNotices(changes, false))
	})

	t.Run("enabled switch reports additions and removals", func(t *testing.T) {
		got := managedChannelModelNotices(changes, true)
		require.Equal(t, []string{
			"1208 / 不降智 Pro: models updated (added gpt-6.2-astra,gpt-6.2-sol, removed -)",
			"聪明 / 稳定分组 / 原生账号: models updated (added -, removed gpt-6.2-sol)",
		}, got)
	})

	t.Run("no drift means no notice even when enabled", func(t *testing.T) {
		require.Empty(t, managedChannelModelNotices(nil, true))
	})
}
