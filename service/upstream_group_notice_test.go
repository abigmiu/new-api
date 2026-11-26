package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/setting/config"
	"github.com/stretchr/testify/require"
)

// TestSendUpstreamGroupNoticeHonoursSwitch protects the module's single outbound
// choke point: price changes, removed groups, provisioning failures, sync
// failure recovery and model-list drift all go through this function, so the page
// switch must silence them together and must never touch the sync itself.
func TestSendUpstreamGroupNoticeHonoursSwitch(t *testing.T) {
	var hits int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	t.Setenv("UPSTREAM_GROUP_FEISHU_WEBHOOK", server.URL)
	t.Cleanup(func() {
		require.NoError(t, setNotifyChangesForTest("false"))
	})

	notices := []string{"1208 / 不降智 Pro: source 0.085 -> 0.001, sale 0.1 -> 0.12"}

	require.NoError(t, setNotifyChangesForTest("false"))
	SendUpstreamGroupNotice(context.Background(), notices)
	require.Equal(t, int32(0), atomic.LoadInt32(&hits), "switch off must not push")

	require.NoError(t, setNotifyChangesForTest("true"))
	SendUpstreamGroupNotice(context.Background(), notices)
	require.Equal(t, int32(1), atomic.LoadInt32(&hits), "switch on must push")

	// An empty notice list never pushes, even with the switch on.
	SendUpstreamGroupNotice(context.Background(), nil)
	require.Equal(t, int32(1), atomic.LoadInt32(&hits), "empty notices must not push")
}

func setNotifyChangesForTest(value string) error {
	return config.GlobalConfig.LoadFromDB(map[string]string{
		"upstream_group_setting.notify_changes": value,
	})
}
