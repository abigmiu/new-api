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
}

var upstreamGroupSetting = UpstreamGroupSetting{
	ModelAllowPrefixes: DefaultModelAllowPrefixes,
}

func init() {
	config.GlobalConfig.Register(ConfigName, &upstreamGroupSetting)
}

// GetModelAllowPrefixes returns a copy so callers cannot mutate the live
// setting through the returned slice.
func GetModelAllowPrefixes() []string {
	return append([]string(nil), upstreamGroupSetting.ModelAllowPrefixes...)
}
