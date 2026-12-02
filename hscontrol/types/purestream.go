package types

import "strings"

// PureStreamRelayMode 控制 PureStream 节点能否使用内嵌 DERP 中继。
type PureStreamRelayMode string

const (
	// PureStreamRelayModeOff 默认值：只有显式带中继权益 tag 的节点可以使用
	// relay，其余节点只保留 STUN（打洞）能力。
	PureStreamRelayModeOff PureStreamRelayMode = "off"
	// PureStreamRelayModeOpen 恢复上游行为：所有已注册节点都可以使用 relay。
	PureStreamRelayModeOpen PureStreamRelayMode = "open"
)

// PureStreamRelayTagPrefix 是 PureStream 中继权益 tag 的前缀。
// 目前没有任何节点会带这个 tag（不售卖中转），保留给后续订阅权益使用。
const PureStreamRelayTagPrefix = "tag:pure-relay-"

// PureStreamConfig 是 PureStream fork 的扩展配置。
type PureStreamConfig struct {
	Relay PureStreamRelayConfig
}

// PureStreamRelayConfig 控制 DERP relay 准入。
type PureStreamRelayConfig struct {
	Mode PureStreamRelayMode
}

// NodeMayUseRelay 判断节点是否允许使用内嵌 DERP 中继。
//
// 语义：
//   - mode=open：保持上游行为，所有已注册节点放行；
//   - mode=off：只有带 tag:pure-relay-* 的节点放行，其余节点（包括 Home/Player
//     和运维节点）一律拒绝。归属校验在服务端 DERP admission 完成，改过的客户端
//     无法绕过。
func (c PureStreamConfig) NodeMayUseRelay(node NodeView) bool {
	if c.Relay.Mode == PureStreamRelayModeOpen {
		return true
	}
	if !node.Valid() {
		return false
	}

	return TagsMayUseRelay(node.Tags().AsSlice())
}

// TagsMayUseRelay 判断一组 tag 是否包含中继权益。
// v0.29.8 的 tags 是单一集合，这里只认显式的中继 tag；节点身份 tag 不再隐含放行。
func TagsMayUseRelay(tags []string) bool {
	for _, tag := range tags {
		if strings.HasPrefix(tag, PureStreamRelayTagPrefix) {
			return true
		}
	}

	return false
}
