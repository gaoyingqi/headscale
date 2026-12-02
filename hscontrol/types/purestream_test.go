package types

import "testing"

// TestTagsMayUseRelay 只认显式的中继权益 tag；身份 tag 不再隐含放行。
func TestTagsMayUseRelay(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		tags []string
		want bool
	}{
		{"nil", nil, false},
		{"empty", []string{}, false},
		{"home-identity-only", []string{"tag:pure-home-fam-a"}, false},
		{"player-identity-only", []string{"tag:pure-player-fam-a-uid"}, false},
		{"relay-only", []string{PureStreamRelayTagPrefix + "fam-a"}, true},
		{"identity-plus-relay", []string{"tag:pure-home-fam-a", PureStreamRelayTagPrefix + "fam-a"}, true},
		{"unrelated-tag", []string{"tag:server"}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := TagsMayUseRelay(tc.tags); got != tc.want {
				t.Fatalf("TagsMayUseRelay(%v)=%v want %v", tc.tags, got, tc.want)
			}
		})
	}
}

// TestPureStreamRelayModeOpenAllows 确认 open 模式保留上游行为。
func TestPureStreamRelayModeOpenAllows(t *testing.T) {
	t.Parallel()

	cfg := PureStreamConfig{Relay: PureStreamRelayConfig{Mode: PureStreamRelayModeOpen}}
	if !cfg.NodeMayUseRelay(NodeView{}) {
		t.Fatal("open 模式必须放行（包括无效 NodeView 的空值场景由调用方保证）")
	}
}

// TestPureStreamRelayModeOffDeniesInvalidNode 确认 off 模式对无效节点 fail-closed。
func TestPureStreamRelayModeOffDeniesInvalidNode(t *testing.T) {
	t.Parallel()

	cfg := PureStreamConfig{Relay: PureStreamRelayConfig{Mode: PureStreamRelayModeOff}}
	if cfg.NodeMayUseRelay(NodeView{}) {
		t.Fatal("off 模式对无效节点必须拒绝")
	}
}
