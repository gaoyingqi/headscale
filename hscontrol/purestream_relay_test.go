package hscontrol

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/juanfont/headscale/hscontrol/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

// registerRelayTestNode 用带 tags 的 PreAuthKey 注册一个节点，返回 NodeKey。
func registerRelayTestNode(
	t *testing.T,
	app *Headscale,
	user *types.User,
	tags []string,
	hostname string,
) key.NodePublic {
	t.Helper()

	pak, err := app.state.CreatePreAuthKey(user.TypedID(), true, false, nil, tags)
	require.NoError(t, err)

	machineKey := key.NewMachine()
	nodeKey := key.NewNode()

	regReq := tailcfg.RegisterRequest{
		Auth: &tailcfg.RegisterResponseAuth{
			AuthKey: pak.Key,
		},
		NodeKey: nodeKey.Public(),
		Hostinfo: &tailcfg.Hostinfo{
			Hostname: hostname,
		},
		Expiry: time.Now().Add(24 * time.Hour),
	}

	resp, err := app.handleRegisterWithAuthKey(regReq, machineKey.Public())
	require.NoError(t, err)
	require.True(t, resp.MachineAuthorized)

	return nodeKey.Public()
}

// admitRelayRequest 直接调用 DERP admission 处理函数并解析 Allow。
func admitRelayRequest(t *testing.T, app *Headscale, nodeKey key.NodePublic) bool {
	t.Helper()

	body, err := json.Marshal(tailcfg.DERPAdmitClientRequest{NodePublic: nodeKey})
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, "/verify", bytes.NewReader(body),
	)

	var out bytes.Buffer

	require.NoError(t, app.handleVerifyRequest(req, &out))

	var resp tailcfg.DERPAdmitClientResponse
	require.NoError(t, json.Unmarshal(out.Bytes(), &resp))

	return resp.Allow
}

// TestDERPAdmissionDeniesRelayByDefault 默认 mode=off：普通 PureStream 节点
// 被拒绝 relay，只有显式带 tag:pure-relay-* 的节点放行。
func TestDERPAdmissionDeniesRelayByDefault(t *testing.T) {
	app := createTestApp(t, func(cfg *types.Config) {
		cfg.PureStream.Relay.Mode = types.PureStreamRelayModeOff
	})

	user := app.state.CreateUserForTest("relay-off-user")

	plain := registerRelayTestNode(t, app, user, []string{"tag:pure-home-fam-a"}, "home-a")
	assert.False(t, admitRelayRequest(t, app, plain),
		"默认必须拒绝未带中继权益的节点")

	entitled := registerRelayTestNode(t, app, user, []string{
		"tag:pure-home-fam-b",
		types.PureStreamRelayTagPrefix + "fam-b",
	}, "home-b")
	assert.True(t, admitRelayRequest(t, app, entitled),
		"显式中继 tag 必须放行（后续订阅权益入口）")

	unknown := key.NewNode().Public()
	assert.False(t, admitRelayRequest(t, app, unknown),
		"未注册节点必须拒绝")
}

// TestDERPAdmissionAllowsUntaggedPureNodeInOffMode mode=off 不再对运维/CLI 节点
// 做隐式放行：没有中继 tag 就拒绝。
func TestDERPAdmissionAllowsUntaggedPureNodeInOffMode(t *testing.T) {
	app := createTestApp(t, func(cfg *types.Config) {
		cfg.PureStream.Relay.Mode = types.PureStreamRelayModeOff
	})

	user := app.state.CreateUserForTest("relay-untagged-user")
	untagged := registerRelayTestNode(t, app, user, nil, "cli-node")

	assert.False(t, admitRelayRequest(t, app, untagged),
		"无 tag 节点同样拒绝 relay")
}

// TestDERPAdmissionOpenModeAllowsAll mode=open 保留上游行为，用于排障/回退。
func TestDERPAdmissionOpenModeAllowsAll(t *testing.T) {
	app := createTestApp(t, func(cfg *types.Config) {
		cfg.PureStream.Relay.Mode = types.PureStreamRelayModeOpen
	})

	user := app.state.CreateUserForTest("relay-open-user")
	node := registerRelayTestNode(t, app, user, []string{"tag:pure-home-fam-c"}, "home-c")

	assert.True(t, admitRelayRequest(t, app, node),
		"mode=open 必须保持上游放行行为")
}
