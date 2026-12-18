package validation

import "github.com/maccavelli/go-mcp-lib/codec"

// MessageBounds is the in-process codec bound for a JSON-RPC message.
// The session frame still limits each message on the wire. Encoding and
// decoding follow this ceiling, 64 MiB, so a value under the sender's frame
// can be built. Depth, numeric-token and exponent bounds stay at the codec
// defaults. Each call returns a new value.
func MessageBounds() codec.Bounds {
	bounds := codec.DefaultBounds()
	bounds.MaxFrameBytes = 64 << 20
	return bounds
}
