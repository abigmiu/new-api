package upstream_group_setting

import (
	"github.com/QuantumNous/new-api/setting/config"
)

// ConfigName is the option namespace: keys are stored as
// "upstream_group_setting.<field>".
const ConfigName = "upstream_group_setting"

// ModelAllowPrefixesField is the option field holding the model-name prefixes a
// managed upstream may mirror onto a local channel.
const ModelAllowPrefixesField = "model_allow_prefixes"

// NotifyChangesField is the option field gating every notification this module
// pushes to the operator: price changes, removed groups, provisioning or key
// failures, sync failure and recovery, and model-list drift.
const NotifyChangesField = "notify_changes"

// DefaultModelAllowPrefixes lists the current model families. A managed upstream
// usually keeps advertising retired generations, image and video models long
// after they stopped being sold here; those fall outside these prefixes and stay
// off the local channel list.
var DefaultModelAllowPrefixes = []string{
	"gpt-5.6",
	"gpt-6",
	"claude-opus-4-8",
	"claude-opus-5",
	"claude-sonnet-5",
	"claude-fable-5",
	"claude-haiku-5",
	"grok-4.7",
	"codex-auto-review",
}

type UpstreamGroupSetting struct {
	ModelAllowPrefixes []string `json:"model_allow_prefixes"`
	// NotifyChanges only gates the push, never the synchronization: bindings,
	// prices and mirrored model lists keep tracking their upstream either way.
	// It defaults to off because an upstream that flaps its /v1/models listing
	// would otherwise notify on every refresh pass.
	NotifyChanges bool `json:"notify_changes"`
}

var upstreamGroupSetting = UpstreamGroupSetting{
	ModelAllowPrefixes: DefaultModelAllowPrefixes,
	NotifyChanges:      false,
}

func init() {
	config.GlobalConfig.Register(ConfigName, &upstreamGroupSetting)
}

// GetModelAllowPrefixes returns a copy so callers cannot mutate the live
// setting through the returned slice.
func GetModelAllowPrefixes() []string {
	return append([]string(nil), upstreamGroupSetting.ModelAllowPrefixes...)
}

// GetNotifyChanges reports whether upstream-group notifications may be pushed to
// the operator's notification channel.
func GetNotifyChanges() bool {
	return upstreamGroupSetting.NotifyChanges
}
