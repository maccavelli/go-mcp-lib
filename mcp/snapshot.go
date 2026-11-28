package mcp

import "github.com/maccavelli/go-mcp-lib/codec"

func cloneValue[T any](source T) (T, error) {
	var result T
	body, err := codec.Marshal(source, codec.DefaultBounds())
	if err == nil {
		err = codec.Unmarshal(body, &result, codec.DefaultBounds())
	}
	return result, err
}

func mustClone[T any](source T) T {
	result, err := cloneValue(source)
	if err != nil {
		panic(err)
	} // Only previously validated, private snapshots reach here.
	return result
}
